/**
 * The session's subscription after its name in the inspector, and Plan
 * limits' Continue here (owner, 2026-12-01, translated: "variant C, because
 * I want to always see which subscription I'm on"; variant 2 for Plan).
 *
 * Two Claude Code sign-ins and Codex's are stubbed at the page. The header
 * reads "e2e alpha · Dspv ▾", the ▾ opens Continue on another account with
 * Zen and the current one ticked; the old row under the folder is gone; the
 * config chips say "Up …" and sit on one line; hovering or focusing Zen's
 * Plan row puts Continue here → where its percent was, and a click opens the
 * relay's dialog. At 280 px nothing reaches past the inspector, a long name
 * ellipsizes and the subscription stays whole.
 */
import type { Locator, Page } from '@playwright/test'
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
      signIn('claude', 'default', 'Dspv', 38, 38, 21),
      signIn('claude', 'zen', 'Zen', 9, 66, 29),
    ] },
    { agent: 'codex', label: 'Codex', installed: true, subscriptions: [
      signIn('codex', 'default', 'Own sign-in', 45, 4, 45),
    ] },
  ],
}

async function stub(page: Page): Promise<void> {
  await page.route(/\/v1\/subscriptions$/, (r) => (r.request().method() === 'GET' ? r.fulfill(json(SUBS)) : r.fallback()))
}

async function setWidth(page: Page, px: number): Promise<void> {
  await page.evaluate((w) => document.documentElement.style.setProperty('--app-inspector-w', `${w}px`), px)
  await page.waitForTimeout(150)
}

/** Elements inside `box` that reach past its right edge. */
function overflowing(box: Locator): Promise<string[]> {
  return box.evaluate((sec) => {
    const edge = sec.getBoundingClientRect().right + 0.5
    return [...sec.querySelectorAll<HTMLElement>('*')].filter((el) => el.offsetWidth > 0 && el.getBoundingClientRect().right > edge).map((el) => el.outerHTML.slice(0, 100))
  })
}

test('the subscription follows the name, its ▾ continues on another account, and Plan rows offer Continue here', async ({ app, page }) => {
  await stub(page)
  await app.open()
  await app.openSession('alpha')
  const inspector = page.getByRole('complementary', { name: 'Inspector' })
  const head = inspector.locator('[data-hero-head]')

  // "e2e alpha · Dspv ▾": the subscription in the name's group, a button.
  const acct = head.getByRole('button', { name: /^On Dspv/ })
  await expect(acct).toBeVisible()
  await expect(acct).toHaveText(/·\s*Dspv\s*▾/)
  await expect(head.locator('[data-hero-title] h3')).toHaveText('e2e alpha')
  // The old row under the folder line is gone.
  await expect(inspector.getByRole('button', { name: /Continue on another account…/ })).toHaveCount(0)
  // "Up …", not "uptime …".
  await expect(inspector.locator('[data-hero-started]')).toHaveText(/^Up \S+$/)

  // The menu: Zen to go to, Dspv ticked, Escape closes it back to the button.
  await acct.click()
  const menu = page.getByRole('menu', { name: 'Continue on another account' })
  await expect(menu).toBeVisible()
  await expect(menu.getByRole('menuitemradio')).toHaveCount(2)
  await expect(menu.getByRole('menuitemradio', { name: /Zen/ })).toHaveAttribute('aria-checked', 'false')
  await expect(menu.getByRole('menuitemradio', { name: /Dspv/ })).toHaveAttribute('aria-checked', 'true')
  await page.keyboard.press('Escape')
  await expect(menu).toHaveCount(0)
  await expect(acct).toBeFocused()

  for (const px of [400, 280]) {
    await setWidth(page, px)
    // The config chips on one line.
    const tops = await inspector.locator('[data-hero-config] > *').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().top)))
    expect(new Set(tops).size, `chips on one line at ${px}px`).toBe(1)
    // The name row and the chips row keep inside the hero (the figures'
    // buttons hang their hover pad 4 px past it by design).
    const hero = await inspector.locator('.cockpit-hero').boundingBox()
    for (const sel of ['[data-hero-head]', '[data-hero-config]']) {
      const rights = await inspector.locator(`${sel}, ${sel} *`).evaluateAll((els) => els.filter((e) => (e as HTMLElement).offsetWidth > 0).map((e) => e.getBoundingClientRect().right))
      expect(Math.max(...rights), `${sel} inside at ${px}px`).toBeLessThanOrEqual(hero!.x + hero!.width + 0.5)
    }
  }

  // At 280 px a long name ellipsizes; the subscription stays whole and inside.
  const fit = await head.evaluate((h) => {
    const title = h.querySelector<HTMLElement>('[data-hero-title] h3')!
    title.textContent = 'A very long session name that cannot possibly fit on one line here'
    const b = h.querySelector<HTMLElement>('[data-hero-account]')!.getBoundingClientRect()
    const box = h.getBoundingClientRect()
    return { cut: title.scrollWidth > title.clientWidth, inside: b.left >= box.left && b.right <= box.right + 0.5, whole: h.querySelector<HTMLElement>('[data-hero-account]')!.scrollWidth <= h.querySelector<HTMLElement>('[data-hero-account]')!.clientWidth + 0.5 }
  })
  expect(fit).toEqual({ cut: true, inside: true, whole: true })

  // The menu opened at 280 px stays inside the inspector.
  await acct.click()
  await expect(menu).toBeVisible()
  const [m, side] = await Promise.all([menu.boundingBox(), inspector.boundingBox()])
  expect(m!.x).toBeGreaterThanOrEqual(side!.x)
  expect(m!.x + m!.width).toBeLessThanOrEqual(side!.x + side!.width + 0.5)
  await page.keyboard.press('Escape')

  // Plan limits: the session's row says now; Zen's, hovered, Continue here →.
  const plan = inspector.getByRole('region', { name: 'Plan limits' })
  const rows = plan.locator('[data-plan-row]')
  await expect(rows).toHaveCount(3)
  await expect(rows.first().locator('[data-plan-now]')).toHaveText('now')
  const zen = plan.locator('[data-plan-row="claude:zen"]')
  await expect(zen.locator('[data-plan-left]')).toBeVisible()
  await expect(plan.locator('[data-plan-row="codex:default"] [data-plan-continue]')).toHaveCount(0)
  await expect(rows.first().locator('[data-plan-continue]')).toHaveCount(0)
  await zen.hover()
  const go = zen.getByRole('button', { name: 'Continue on Zen' })
  await expect(go).toBeVisible()
  await expect(go).toHaveText('Continue here →')
  await expect(zen.locator('[data-plan-left]')).toBeHidden()
  expect(await overflowing(plan)).toEqual([])
  const sideways = await inspector.evaluate((el) => el.scrollWidth - el.clientWidth)
  expect(sideways).toBeLessThanOrEqual(0)

  // Keyboard: the row, then its action, with a visible ring.
  await page.mouse.move(0, 0)
  await zen.focus()
  await expect(go).toBeVisible()
  await page.keyboard.press('Tab')
  await expect(go).toBeFocused()
  expect(await go.evaluate((el) => getComputedStyle(el).boxShadow)).not.toBe('none')

  // The click opens the relay's confirm; nothing starts until it is pressed.
  await page.keyboard.press('Enter')
  const dialog = page.getByRole('dialog', { name: 'Continue in Claude Code · Zen' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('not the same')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toHaveCount(0)
})
