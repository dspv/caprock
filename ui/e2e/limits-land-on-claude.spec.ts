/**
 * A tap on a way into the plan limits (the inspector's Plan limits › on the
 * desktop since 2026-12-01, the phone home's line) lands with Claude's limits at the top of the
 * view (owner, 2026-11-29, translated: "it takes me to the block and there I
 * see Codex's limits; to see Claude's I have to scroll"). Several Claude and
 * Codex sign-ins are stubbed at the page, the list answering late as the
 * daemon's does; the landing is read on the desktop app at 1440 px and on the
 * phone home at 390 px, the first tap and a tap again after scrolling away.
 */
import { devices, type Page } from '@playwright/test'
import { expect, test } from './fixtures'

const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })
const NOW_S = Math.floor(Date.now() / 1000)
const win = (window: 'five_hour' | 'seven_day', used: number) => ({
  window, used_percentage: used, resets_at: NOW_S + (window === 'five_hour' ? 3 : 3 * 24) * 3600, observed_at: Date.now() - 60_000,
})
const signIn = (agent: 'claude' | 'codex', id: string, label: string, isDefault: boolean, used: number) => ({
  id, agent, label, default: isDefault, preferred: isDefault, dir: `/tmp/${id}`, signed_in: true,
  login_command: `${agent} login`, windows: [win('five_hour', used), win('seven_day', used + 10)],
  sessions_7d: 3, cost_7d_usd: 12, running: 0,
})
const SUBS = {
  agents: [
    { agent: 'claude', label: 'Claude Code', installed: true, subscriptions: [
      signIn('claude', 'default', 'Claude Max', true, 41),
      signIn('claude', 'work', 'Work Max', false, 22),
      signIn('claude', 'spare', 'Spare Pro', false, 9),
    ] },
    { agent: 'codex', label: 'Codex', installed: true, subscriptions: [
      signIn('codex', 'codex', 'Codex', true, 15),
      signIn('codex', 'codex-2', 'Codex team', false, 4),
    ] },
  ],
}
const LIMITS = {
  rate_limits: { five_hour: { used_percentage: 41, resets_at: NOW_S + 3 * 3600 }, seven_day: { used_percentage: 51, resets_at: NOW_S + 3 * 86400 } },
  codex_rate_limits: { five_hour: { used_percentage: 15, resets_at: NOW_S + 3 * 3600, observed_at: Date.now() - 60_000 }, seven_day: { used_percentage: 25, resets_at: NOW_S + 3 * 86400, observed_at: Date.now() - 60_000 } },
}

/** Stubs what Cost's limits read; the sign-ins answer late, as a busy daemon does. */
async function stub(page: Page): Promise<void> {
  await page.route(/\/v1\/stats\/summary\b/, (r) => r.fulfill(json({
    range: '30d', from_ms: Date.now() - 30 * 86_400_000, sessions: 4, active_sessions: 0, turns: 200, tool_calls: 50,
    tokens_in: 1_000_000, tokens_out: 100_000, cache_read: 5_000_000, cache_write: 200_000, cost_usd: 321,
    models: [{ model: 'claude-opus-4-6', cost_usd: 300, turns: 150 }, { model: 'gpt-5.5', cost_usd: 21, turns: 50 }],
    projects: [{ project: 'alpha', cost_usd: 200 }, { project: 'beta', cost_usd: 121 }],
    pricing_version: '2026-08-01', throttles: 0,
    savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0.5, cut_pct: 0 },
    burn: { window_min: 5, usd_per_hour: 0, tokens_per_min: 0, turns: 0 },
    ...LIMITS,
  })))
  await page.route(/\/v1\/stats\/limits\b/, (r) => r.fulfill(json(LIMITS)))
  await page.route(/\/v1\/subscriptions$/, async (r) => {
    if (r.request().method() !== 'GET') return r.fallback()
    await new Promise((res) => setTimeout(res, 900))
    await r.fulfill(json(SUBS))
  })
}

/**
 * Where the Claude and Codex blocks sit below the top of the screen's
 * scroller (the app's dashboard box, or the page), once the landing settled.
 */
async function landing(page: Page) {
  await expect(page.locator('#plan-limits [data-sub-agent="claude"]')).toBeVisible()
  // Long enough for the late list and any re-settle.
  await page.waitForTimeout(1500)
  return page.evaluate(() => {
    let box = document.getElementById('plan-limits')!.parentElement
    while (box && !(box.scrollHeight > box.clientHeight && /(auto|scroll)/.test(getComputedStyle(box).overflowY))) box = box.parentElement
    const viewTop = box ? box.getBoundingClientRect().top : 0
    const top = (sel: string) => Math.round(document.querySelector(sel)!.getBoundingClientRect().top - viewTop)
    return { claude: top('#plan-limits [data-sub-agent="claude"]'), codex: top('#plan-limits [data-sub-agent="codex"]') }
  })
}

/** Scrolls as the owner had: Codex's block at the top, Claude's above the view. */
async function readOnToCodex(page: Page): Promise<void> {
  await page.evaluate(() => {
    let box = document.getElementById('plan-limits')!.parentElement
    while (box && !(box.scrollHeight > box.clientHeight && /(auto|scroll)/.test(getComputedStyle(box).overflowY))) box = box.parentElement
    const scroller = box ?? (document.scrollingElement as HTMLElement)
    const viewTop = box ? box.getBoundingClientRect().top : 0
    scroller.scrollTop += document.querySelector('#plan-limits [data-sub-agent="codex"]')!.getBoundingClientRect().top - viewTop
  })
  await page.waitForTimeout(300)
}

function claudeOnTop(at: Awaited<ReturnType<typeof landing>>, what: string) {
  // Claude's block is in view, near the top (under the panel's title): not
  // above it with Codex's in its place.
  expect(at.claude, `${what}: Claude's limits start above the view (${JSON.stringify(at)})`).toBeGreaterThanOrEqual(0)
  expect(at.claude, `${what}: Claude's limits are not at the top (${JSON.stringify(at)})`).toBeLessThan(160)
}

/** The inspector's Plan limits ›, beside a session: since 2026-12-01 the desktop's way in (the sidebar's bar is gone). */
const openLimits = (page: Page) => page.getByRole('region', { name: 'Plan limits' }).getByRole('link', { name: 'Open plan limits' })

test('the inspector’s › lands on Claude: the first tap, and again from the session', async ({ app, page }) => {
  await stub(page)
  await app.open()
  const s = await app.openSession('alpha')
  await openLimits(page).click()
  claudeOnTop(await landing(page), 'first tap')
  // Read on to Codex, go back to the session, and tap again.
  await readOnToCodex(page)
  await app.tabs.getByRole('tab', { name: new RegExp(`^${s.name}`) }).click()
  await openLimits(page).click()
  claudeOnTop(await landing(page), 'a tap from the session again')
})

test('the landing gives way to a reader who scrolls before the list arrives', async ({ app, page }) => {
  await stub(page)
  await app.open()
  await app.openSession('alpha')
  await openLimits(page).click()
  await expect(page.locator('#plan-limits')).toBeVisible()
  // The sign-ins answer 900 ms late; the reader scrolls on before that.
  await page.mouse.move(900, 500)
  await page.mouse.wheel(0, 700)
  const at = await landing(page)
  expect(at.claude, `the landing pulled the reader back (${JSON.stringify(at)})`).toBeLessThan(0)
})

test('the phone line lands on Claude, the first tap and the next', async ({ browser, stand }) => {
  const ctx = await browser.newContext({ ...devices['Pixel 7'], viewport: { width: 390, height: 844 }, screen: { width: 390, height: 844 } })
  const page = await ctx.newPage()
  await stub(page)
  // The Add to Home Screen hint (lib/phonehome INSTALL_HINT_KEY), dismissed: it covers the line.
  await page.addInitScript((k) => { try { localStorage.setItem(k, '1') } catch { /* none */ } }, 'caprock.phone.installHint')
  await page.goto(`${stand.pageURL}/#/`)
  const line = page.locator('[data-phone-limits]')
  await line.click()
  claudeOnTop(await landing(page), 'first tap')
  await readOnToCodex(page)
  await page.evaluate(() => { location.hash = '#/' })
  await line.click()
  claudeOnTop(await landing(page), 'a tap from the phone home')
  await ctx.close()
})
