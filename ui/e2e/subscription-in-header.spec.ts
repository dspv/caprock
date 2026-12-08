/**
 * The session's subscription after its name in the inspector, and Plan
 * limits' Continue here (owner, 2026-12-01, translated: "variant C, because
 * I want to always see which subscription I'm on"; variant 2 for Plan).
 *
 * The spec starts its own session (the stand's shared ones are driven by
 * other specs) and reads the inspector, never the terminal. Two Claude Code
 * sign-ins and Codex's are stubbed at the page. The header reads "e2e acct
 * header · Dspv ▾", the ▾ opens Move this conversation with Zen (a
 * move), Codex (a relay from a summary) and the current one ticked; the old
 * row under the folder is gone; the config chips say "Up …" and sit on one
 * line; Plan limits shows the session's own, big, with its plan button and
 * Zen and Codex as tiles (mockup B+C, owner, 2026-12-02), hovering
 * changes nothing, Zen is a move asked in one line under the block, and
 * Confirm calls continue-on with Zen (held at the page, so nothing moves).
 * Codex opens the relay's dialog instead. At 280 px nothing reaches past the
 * inspector, a long name ellipsizes and the subscription stays whole. Two
 * neighbours, stubbed at the page, put a *2 here* pill on the name row that
 * adds no line, and its list's states stand in one right-aligned column.
 */
import type { Locator, Page, Route } from '@playwright/test'
import { expect, stopAgent, test, type App } from './fixtures'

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

/** Two other sessions in the folder, stubbed at the page: the *2 here* pill on the name row. */
const neighbour = (id: string, name: string, sub: string, doing?: string) => ({
  session_id: id, name, agent: 'claude', agent_label: 'Claude Code', subscription: sub, subscription_label: sub === 'zen' ? 'Zen' : 'Dspv',
  branch: 'fix/retry', status: 'active', ...(doing ? { doing } : {}), files: [], started_by_caprock: false, receives: 'hooks',
})

async function stub(page: Page): Promise<void> {
  await page.route(/\/v1\/subscriptions$/, (r) => (r.request().method() === 'GET' ? r.fulfill(json(SUBS)) : r.fallback()))
  await page.route(/\/v1\/neighbours\?/, (r) => {
    const sid = new URL(r.request().url()).searchParams.get('session') ?? ''
    return r.fulfill(json({
      on: true, session_id: sid, checkout: '/tmp', messages: [], notes: [],
      neighbours: [neighbour('nb-hdr-1', 'Fix login', 'zen', 'Running tests in payments/'), neighbour('nb-hdr-2', 'A router rewrite with a much longer name', 'default')],
    }))
  })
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

/**
 * A session of this spec's own, named, in the alpha project's folder: the
 * stand's shared sessions are driven by other specs (redraw's subagents
 * scroll alpha's terminal), and what this spec reads must be its own.
 */
async function startOwn(app: App, name: string): Promise<string> {
  const d = app.stand.daemonURL
  const r = await fetch(`${d}/v1/agents`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ cwd: app.session('alpha').cwd }) })
  const { session_id: id } = await r.json() as { session_id: string }
  expect(r.ok && id, 'spawn').toBeTruthy()
  const n = await fetch(`${d}/v1/sessions/${id}/name`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }) })
  expect(n.ok, 'name').toBe(true)
  return id
}

const NAME = 'e2e acct header'

test('the subscription follows the name, its ▾ moves the conversation, and Plan limits’ other line offers the move', async ({ app, page }) => {
  const id = await startOwn(app, NAME)
  try {
    await body(app, page)
  } finally {
    // This stand started it, so this stand stops it (rule 7) — the page
    // closed first: a tab still open on an agent that ends becomes a shell.
    await page.close()
    await stopAgent(app.stand.daemonURL, id)
  }
})

async function body(app: App, page: Page): Promise<void> {
  await stub(page)
  await app.open()
  await app.row(NAME).first().click()
  await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${NAME}`), selected: true })).toBeVisible()
  const inspector = page.getByRole('complementary', { name: 'Inspector' })
  const head = inspector.locator('[data-hero-head]')
  // The inspector's header is what this spec reads, not the terminal.
  await expect(head.locator('[data-hero-title] h3')).toHaveText(NAME)

  // "e2e acct header · Dspv ▾": the subscription in the name's group, a button.
  const acct = head.getByRole('button', { name: /^On Dspv/ })
  await expect(acct).toBeVisible()
  await expect(acct).toHaveText(/^\s*Dspv\s*$/)
  await expect(acct.locator('[data-account-chevron]')).toBeVisible()
  // The old row under the folder line is gone.
  await expect(inspector.getByRole('button', { name: /Continue on another account…/ })).toHaveCount(0)
  // "Up …", not "uptime …".
  await expect(inspector.locator('[data-hero-started]')).toHaveText(/^Up \S+$/)

  // The menu: Zen to move to, Codex from a summary, Dspv ticked; Escape
  // closes it back to the button.
  await acct.click()
  const menu = page.getByRole('menu', { name: 'Move this conversation' })
  await expect(menu).toBeVisible()
  await expect(menu.getByRole('menuitemradio')).toHaveCount(3)
  await expect(menu.getByRole('menuitemradio', { name: /Zen/ })).toHaveAttribute('data-go', 'move')
  await expect(menu.getByRole('menuitemradio', { name: /Zen/ })).not.toHaveAttribute('aria-disabled', 'true')
  await expect(menu.getByRole('menuitemradio', { name: 'Codex' })).toHaveAttribute('data-go', 'relay')
  await expect(menu.getByRole('menuitemradio', { name: /Dspv/ })).toHaveAttribute('aria-checked', 'true')
  await page.keyboard.press('Escape')
  await expect(menu).toHaveCount(0)
  await expect(acct).toBeFocused()

  // Codex opens the relay's dialog: a new session from a summary.
  await acct.click()
  await menu.getByRole('menuitemradio', { name: 'Codex' }).click()
  const relay = page.getByRole('dialog', { name: 'Continue in Codex · Own sign-in' })
  await expect(relay).toBeVisible()
  await expect(relay).toContainText('not the same')
  await relay.getByRole('button', { name: 'Cancel' }).click()
  await expect(relay).toHaveCount(0)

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

  // The *2 here* pill sits on the name row, whole and inside it, after the
  // folder; it adds no line to the hero, and its list's states line up in
  // one right-aligned column (owner, 2026-12-08).
  const pill = head.locator('> [data-neighbours]')
  await expect(pill).toHaveText(/^\s*2 here\s*$/)
  const sits = await head.evaluate((h) => {
    const p = h.querySelector<HTMLElement>(':scope > [data-neighbours]')!
    const b = p.getBoundingClientRect()
    const box = h.getBoundingClientRect()
    const withIt = box.height
    p.style.display = 'none'
    const without = h.getBoundingClientRect().height
    p.style.display = ''
    const place = h.querySelector(':scope > [data-hero-place]')
    return {
      inside: b.left >= box.left - 0.5 && b.right <= box.right + 0.5,
      whole: p.scrollWidth <= p.clientWidth + 0.5,
      after: !place || !!(place.compareDocumentPosition(p) & Node.DOCUMENT_POSITION_FOLLOWING),
      noLine: withIt === without,
    }
  })
  expect(sits).toEqual({ inside: true, whole: true, after: true, noLine: true })
  await pill.click()
  const here = page.getByRole('menu', { name: 'Sessions in this folder' })
  await expect(here.locator('[data-neighbour]')).toHaveCount(2)
  await expect(here.locator('[data-neighbour="nb-hdr-1"] [data-neighbour-sub]')).toHaveText('Running tests in payments/ · fix/retry')
  await expect(here.locator('[data-neighbour="nb-hdr-2"] [data-neighbour-sub]')).toHaveText('fix/retry')
  const edges = await here.locator('[data-neighbour-state]').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().right)))
  expect(new Set(edges).size, 'the states in one right-aligned column').toBe(1)
  const starts = await here.locator('[data-neighbour-name]').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().left)))
  expect(new Set(starts).size, 'the names start at one edge').toBe(1)
  const [hm, hs] = await Promise.all([here.boundingBox(), inspector.boundingBox()])
  expect(hm!.x).toBeGreaterThanOrEqual(hs!.x)
  expect(hm!.x + hm!.width).toBeLessThanOrEqual(hs!.x + hs!.width + 0.5)
  await page.keyboard.press('Escape')
  await expect(here).toHaveCount(0)
  await expect(pill).toBeFocused()

  // The menu opened at 280 px stays inside the inspector.
  await acct.click()
  await expect(menu).toBeVisible()
  const [m, side] = await Promise.all([menu.boundingBox(), inspector.boundingBox()])
  expect(m!.x).toBeGreaterThanOrEqual(side!.x)
  expect(m!.x + m!.width).toBeLessThanOrEqual(side!.x + side!.width + 0.5)
  await page.keyboard.press('Escape')
  await expect(menu).toHaveCount(0)

  // Picked from the header, the question sits under the name row and the
  // hero keeps its one column: a col-span-2 there made the grid a second,
  // implicit column and squeezed the name, the folder and the figures into
  // half the panel (owner, 2026-12-08). Asked here, before the inspector
  // scrolls (a scroll closes the menu); taken back with Escape, so the
  // keyboard checks below still see a keyboard user.
  const heroBox = await inspector.locator('.cockpit-hero').boundingBox()
  await acct.click()
  await expect(menu).toBeVisible()
  await menu.getByRole('menuitemradio', { name: /Zen/ }).click()
  const headAsk = inspector.locator('.cockpit-hero > [data-move-confirm]')
  await expect(headAsk).toBeVisible()
  const [headW, askW, heroW] = await Promise.all([head.boundingBox(), headAsk.boundingBox(), inspector.locator('.cockpit-hero').boundingBox()])
  expect(Math.round(heroW!.width)).toBe(Math.round(heroBox!.width))
  expect(Math.round(headW!.width)).toBe(Math.round(heroW!.width))
  expect(Math.round(askW!.width)).toBe(Math.round(heroW!.width))
  await expect(headAsk.getByRole('button', { name: 'Confirm' })).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(headAsk).toHaveCount(0)

  // Plan limits (owner, 2026-12-02, mockup B+C): the session's own, big,
  // with its plan button; Zen and Codex as tiles, Zen a move.
  const plan = inspector.getByRole('region', { name: 'Plan limits' })
  const rows = plan.locator('[data-plan-row]')
  await expect(rows).toHaveCount(3)
  const own = plan.locator('[data-plan-own] [data-plan-row]')
  await expect(own).toHaveAttribute('data-plan-row', 'claude:default')
  await expect(own.locator('[data-plan-button]')).toBeVisible()
  await expect(plan.locator('[data-plan-now]')).toHaveCount(0)
  const zen = plan.locator('[data-plan-others] [data-plan-row="claude:zen"]')
  await expect(zen.locator('[data-plan-left]')).toHaveText('34%')
  await expect(plan.locator('[data-plan-row="codex:default"] [data-plan-continue]')).toHaveCount(0)
  await expect(own.locator('[data-plan-continue]')).toHaveCount(0)
  // Hovering changes nothing: the block keeps its height, nothing appears.
  const before = await plan.evaluate((el) => ({ h: el.getBoundingClientRect().height, n: el.querySelectorAll('*').length }))
  await zen.hover()
  await own.hover()
  const after = await plan.evaluate((el) => ({ h: el.getBoundingClientRect().height, n: el.querySelectorAll('*').length }))
  expect(after).toEqual(before)
  const go = zen.getByRole('button', { name: /^Continue on Zen\./ })
  await expect(go).toBeVisible()
  await expect(zen.locator('[data-plan-left]')).toBeVisible()
  expect(await overflowing(plan)).toEqual([])
  const sideways = await inspector.evaluate((el) => el.scrollWidth - el.clientWidth)
  expect(sideways).toBeLessThanOrEqual(0)

  // Keyboard: the move is a tab stop with a visible ring.
  await page.mouse.move(0, 0)
  await go.focus()
  await expect(go).toBeFocused()
  expect(await go.evaluate((el) => getComputedStyle(el).boxShadow)).not.toBe('none')

  // The click asks in one line under the block; nothing is sent until Confirm.
  // continue-on is held at the page: answered, the tab would follow a
  // session the stand does not have, and the stand's own must stay.
  const sent: string[] = []
  const held: Route[] = []
  await page.route(/\/v1\/sessions\/[^/]+\/continue-on$/, (r) => {
    sent.push(r.request().postData() ?? '')
    held.push(r)
  })
  await page.keyboard.press('Enter')
  const ask = plan.getByRole('group', { name: 'Move this conversation to Zen' })
  await expect(ask).toBeVisible()
  await expect(ask).toContainText('Move this conversation to Zen? It continues there with its full history; this session ends.')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  expect(await overflowing(plan)).toEqual([])
  expect(sent).toEqual([])
  await expect(ask.getByRole('button', { name: 'Confirm' })).toBeFocused()
  await ask.getByRole('button', { name: 'Confirm' }).click()
  await expect.poll(() => sent.map((b) => JSON.parse(b) as { target: string })).toEqual([{ target: 'zen' }])
  await expect(ask.getByRole('button', { name: 'Moving…' })).toBeDisabled()
  await ask.getByRole('button', { name: 'Cancel' }).click()
  await expect(ask).toHaveCount(0)
}
