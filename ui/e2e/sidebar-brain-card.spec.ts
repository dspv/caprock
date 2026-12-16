/**
 * The sidebar's bottom: the open 2nd Brain card and the footer under it
 * (owner, 2026-11-30, translated, of a screenshot where *2nd Brain Cloud…*
 * ran under the *Ops ⇧⌘1* row: "look how crooked this renders"; "Ops should
 * move somewhere"; "that limit shows nothing useful").
 *
 * - The card is the graph and one number, *6,462 memories*: no *Limit
 *   reached*, no queue, no bar, no backup line; a short warn line only when
 *   something waits on the user (*Needs an agent*); and 2nd Brain Cloud's
 *   one quiet line (owner, 2026-12-16), one line at every width.
 * - A private module (ADR-076) is a square button at the end of the Settings
 *   row, its initial, *Ops · ⇧⌘1* in its tooltip, marked while it is open; it
 *   has no row of its own.
 * - At every sidebar width (240–320px) and window height down to 540px, no
 *   element of the card reaches outside it, and the card never meets the
 *   footer: none of this shows in jsdom.
 *
 * With CAPROCK_SHOTS_DIR set it photographs the bottom of the sidebar, light
 * and dark, normal and short, and the warn state.
 */
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

const shotsDir = process.env.CAPROCK_SHOTS_DIR ? path.resolve(process.env.CAPROCK_SHOTS_DIR) : ''
const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })

const AUTO = {
  chosen: true, on: true, enabled: true, claude_found: true, model: 'haiku', daily_tokens: 300_000, spent: 300_000,
  running: false, pending: 6462, recent: [],
}

/** 2nd Brain with 6,462 memories, the daily limit spent; or with no agent to read with. */
async function brain(page: Page, need = false) {
  const now = Date.now()
  const kinds = ['decision', 'finding', 'idea', 'question']
  const nodes = [
    ...Array.from({ length: 24 }, (_, i) => ({
      id: i + 1, kind: kinds[i % 4], title: `Memory ${i + 1}`, summary: '', source: { project: i % 2 ? 'acme-api' : 'web' },
      manual: false, pinned: false, created_at: now - i * 60_000, updated_at: now - i * 60_000,
    })),
    { id: 100, kind: 'project', title: 'acme-api', summary: '', source: {}, manual: false, pinned: false, created_at: now, updated_at: now },
    { id: 101, kind: 'project', title: 'web', summary: '', source: {}, manual: false, pinned: false, created_at: now, updated_at: now },
    { id: 102, kind: 'topic', title: 'storage', summary: '', source: {}, manual: false, pinned: false, created_at: now, updated_at: now },
  ]
  const edges = nodes.filter((n) => n.id <= 24).flatMap((n) => [
    { from: n.id, to: n.id % 2 ? 100 : 101, kind: 'part_of', weight: 1 },
    ...(n.id % 3 === 0 ? [{ from: n.id, to: 102, kind: 'about', weight: 1 }] : []),
  ])
  const auto = need ? { ...AUTO, claude_found: false, reader_found: false, reader: '', spent: 0, pending: 0 } : AUTO
  await page.route(/\/v1\/brain\/status$/, (r) => r.fulfill(json({ memories: 6462, manual: 0, projects: [], auto })))
  await page.route(/\/v1\/brain\?limit=30$/, (r) => r.fulfill(json({ nodes, edges, total: 6462 })))
  await page.route(/\/v1\/brain\/backup$/, (r) => r.fulfill(json({ on: false, pending: false, has_key: false, key_where: {}, server: 'caprock.dev', min_gap_hours: 6, cloud: { active: false } })))
}

/** One private module, Ops, and its page. */
async function ops(page: Page) {
  await page.route(/\/v1\/admin$/, (r) => r.fulfill(json({ admin: true, modules: ['ops'], installed: [{ id: 'ops', name: 'Ops', url: '/x/ops/' }] })))
  await page.route(/\/x\/ops\/.*$/, (r) => r.fulfill({ status: 200, contentType: 'text/html', body: '<!doctype html><title>Ops</title><p>Ops</p>' }))
}

async function openCard(page: Page) {
  await page.addInitScript(() => {
    try { localStorage.setItem('caprock.app.brain-fold', 'open') } catch { /* no storage */ }
  })
}

/** The card and the footer, measured. */
async function measure(page: Page) {
  return page.evaluate(() => {
    const card = document.querySelector<HTMLElement>('[data-brain-sidebar]')!
    const foot = document.querySelector<HTMLElement>('[data-sidebar-footer]')!
    const r = (el: Element) => { const b = el.getBoundingClientRect(); return { top: b.top, bottom: b.bottom, left: b.left, right: b.right, h: b.height } }
    const c = r(card)
    const spill = [...card.querySelectorAll<HTMLElement>('*')]
      .filter((el) => { const b = el.getBoundingClientRect(); return b.height > 0 && b.width > 0 && getComputedStyle(el).visibility !== 'hidden' })
      .filter((el) => { const b = el.getBoundingClientRect(); return b.bottom > c.bottom + 0.5 || b.top < c.top - 0.5 })
      .map((el) => `${el.tagName.toLowerCase()}${[...el.attributes].filter((a) => a.name.startsWith('data-')).map((a) => `[${a.name}]`).join('')} ${el.textContent?.slice(0, 30)}`)
    return { card: c, footer: r(foot), spill, text: card.querySelector('[data-brain-card]')?.textContent ?? '', vh: window.innerHeight }
  })
}

async function shoot(page: Page, name: string) {
  if (!shotsDir) return
  for (const theme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme: theme })
    await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme)
    await page.waitForTimeout(250)
    const card = (await page.locator('[data-brain-sidebar]').boundingBox())!
    const aside = (await page.getByRole('complementary', { name: 'Projects' }).boundingBox())!
    const vh = page.viewportSize()!.height
    const y = Math.max(0, card.y - 40)
    await page.screenshot({ path: path.join(shotsDir, `sidebar-brain-${name}-${theme}.png`), clip: { x: 0, y, width: aside.x + aside.width + 16, height: vh - y } })
  }
}

for (const height of [900, 700, 600, 540]) {
  test(`at a ${height}px window the open card is the graph and one number, and never meets the footer at 240–320px`, async ({ app, page }) => {
    test.setTimeout(60_000)
    await page.setViewportSize({ width: 1280, height })
    await brain(page)
    await ops(page)
    await openCard(page)
    await app.open()
    const count = page.locator('[data-brain-count-line]')
    await expect(count).toHaveText('6,462 memories')
    // Nothing else in the card but 2nd Brain Cloud's one quiet line (owner,
    // 2026-12-16): no limit, queue, bar or backup line.
    const card = page.locator('[data-brain-card]')
    await expect(card).toHaveText(/^6,462 memoriesOnly on this (Mac|computer) ·Keep a copy in the cloud$/)
    const cloud = page.locator('[data-brain-cloud-card-line="offer"]')
    await expect(card.getByRole('progressbar')).toHaveCount(0)
    await expect(page.locator('[data-brain-sidebar] [data-brain-backup-line], [data-brain-need]')).toHaveCount(0)
    // Ops has no row of its own: it is a square beside Settings.
    const opsButton = page.locator('[data-module-button="ops"]')
    await expect(opsButton).toBeVisible()
    await expect(page.locator('[data-module-rows]')).toHaveCount(0)
    expect(await opsButton.evaluate((b) => !!b.closest('[data-sidebar-footer]') && !!b.closest('[data-settings-line]'))).toBe(true)

    for (const width of [240, 260, 320]) {
      await page.evaluate((w) => document.documentElement.style.setProperty('--app-sidebar-w', `${w}px`), width)
      await page.waitForTimeout(150)
      const m = await measure(page)
      console.log(`${height}px window, ${width}px sidebar: card ${m.card.top.toFixed(0)}–${m.card.bottom.toFixed(0)}, footer from ${m.footer.top.toFixed(0)}`)
      expect(m.spill, `inside the card at ${width}px`).toEqual([])
      expect(m.card.bottom, `the card ends above the footer at ${width}px`).toBeLessThanOrEqual(m.footer.top + 0.5)
      expect(m.footer.bottom, `the footer is whole at ${width}px`).toBeLessThanOrEqual(m.vh + 0.5)
      await expect(count).toBeVisible()
      // The cloud line is one line at every width: it truncates, never wraps.
      await expect(cloud).toBeVisible()
      expect((await cloud.boundingBox())!.height, `one line at ${width}px`).toBeLessThan(20)
    }
    await page.evaluate(() => document.documentElement.style.setProperty('--app-sidebar-w', '260px'))
    if (height === 900 || height === 600) await shoot(page, height === 900 ? 'normal' : 'short')
  })
}

test('a need, and only a need, adds one warn line under the number; it still fits a short window', async ({ app, page }) => {
  await page.setViewportSize({ width: 1280, height: 600 })
  await brain(page, true)
  await ops(page)
  await openCard(page)
  await app.open()
  const need = page.locator('[data-brain-need]')
  await expect(need).toHaveText('Needs an agent')
  for (const width of [240, 260, 320]) {
    await page.evaluate((w) => document.documentElement.style.setProperty('--app-sidebar-w', `${w}px`), width)
    await page.waitForTimeout(150)
    const m = await measure(page)
    expect(m.spill, `inside the card at ${width}px`).toEqual([])
    expect(m.card.bottom).toBeLessThanOrEqual(m.footer.top + 0.5)
  }
  await page.evaluate(() => document.documentElement.style.setProperty('--app-sidebar-w', '260px'))
  await page.setViewportSize({ width: 1280, height: 900 })
  await page.waitForTimeout(150)
  const m = await measure(page)
  expect(m.spill).toEqual([])
  expect(m.card.bottom).toBeLessThanOrEqual(m.footer.top + 0.5)
  await shoot(page, 'warn')
  await need.click()
  await expect(page).toHaveURL(/#\/brain$/)
})

test('2nd Brain Cloud on the card: Keep a copy in the cloud opens the dialog, not the screen; subscribed, Backed up opens Settings', async ({ app, page }) => {
  await brain(page)
  await openCard(page)
  await app.open()
  await page.getByRole('button', { name: 'Keep a copy in the cloud' }).click()
  const dialog = page.getByRole('dialog', { name: '2nd Brain Cloud' })
  await expect(dialog).toBeVisible()
  await expect(page).not.toHaveURL(/#\/brain$/)
  await dialog.locator('[data-dialog-close]').click()
  await expect(dialog).toHaveCount(0)

  await page.unroute(/\/v1\/brain\/backup$/)
  await page.route(/\/v1\/brain\/backup$/, (r) => r.fulfill(json({
    on: true, pending: false, has_key: true, key_where: {}, server: 'caprock.dev', min_gap_hours: 6,
    last_at: Date.now() - 2 * 3_600_000, cloud: { active: true, on_sale: true, has_token: true },
  })))
  await page.reload()
  const line = page.locator('[data-brain-cloud-card-line="ok"]')
  await expect(line).toHaveText('Backed up · 2 h ago')
  await line.getByRole('button').click()
  await expect(page).toHaveURL(/#\/settings\/brain$/)
})

test('Ops is a square button beside Settings: its key in the tooltip, keyboard reachable, marked while open', async ({ app, page }) => {
  await brain(page)
  await ops(page)
  await app.open()
  const b = page.locator('[data-module-button="ops"]')
  await expect(b).toBeVisible()
  const title = await b.getAttribute('title')
  const mac = await page.evaluate(() => /Mac/.test(navigator.platform))
  expect(title).toBe(mac ? 'Ops · ⇧⌘1' : 'Ops · Ctrl+Alt+Shift+1')
  const box = (await b.boundingBox())!
  expect(Math.round(box.width)).toBe(32)
  expect(Math.round(box.height)).toBe(32)
  await expect(b).not.toHaveAttribute('aria-current', 'true')
  await b.focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/#\/x\/ops$/)
  await expect(b).toHaveAttribute('aria-current', 'true')
})
