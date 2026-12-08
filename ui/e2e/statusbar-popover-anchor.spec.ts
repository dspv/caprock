/**
 * Every status-strip card opens right above the item clicked (owner,
 * 2026-12-09, translated: "the modal is in the wrong position — they must
 * open above the place I click; check the others"). Clicking *This Mac
 * 13.3/16 GB* opened the memory card pinned to the window's right edge, far
 * from the figure. Each card now starts at the item's left edge, moved left
 * only as far as it must to stay 8px inside the window, its bottom a few
 * pixels over the item (lib/placeAbove; .ai/04-ui.md § Status strip).
 *
 * The figures are the page's own, as in statusbar-load-group.spec.ts: the
 * stand's `resources` and `footprint` frames are held back and the reads
 * stubbed, with two orphans so the orphans chip is drawn.
 */
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

const GB = 2 ** 30
const MB = 2 ** 20
const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })

function resources(front: string) {
  return {
    at: Date.now(),
    sessions: [{ session_id: front, pid: 4242, cpu_pct: 38.4, mem_bytes: 889 * MB, procs: 6, warm: true, hot: false,
      top: [{ pid: 4242, name: 'claude', cpu_pct: 30, mem_bytes: 700 * MB }] }],
    caprock: {
      daemon: { pid: 1, name: 'caprock', cpu_pct: 1.2, mem_bytes: 400 * MB },
      hosts: { count: 4, mem_bytes: 40 * MB, cpu_pct: 0, orphans: 0, reapable: 0, list: [] },
    },
    thresholds: { cpu_pct: 100, mem_bytes: 4 * GB, after_s: 60, interval_s: 5 },
    memory: {
      label: 'Mac', total: 16 * GB, used: 13.6 * GB, level: 'tight', pressure: 'warn',
      agents: 3.3 * GB, agent_count: 3, caprock: 1.8 * GB, other: 8.5 * GB,
    },
  }
}

function footprint() {
  const list = [0, 1].map((i) => ({
    pid: 48120 + i, started_at: Date.now() - 86_400_000, kind: 'claude', label: 'claude', cmd: 'claude -p "summarise"',
    exe: '/usr/local/bin/claude', mem_bytes: 120 * MB, why: 'A claude whose session ended, still running with no terminal.',
  }))
  return {
    at: Date.now(), daemon_running: true, data_dir: '/tmp/stand', exe: '/tmp/stand/caprock',
    memory: {
      daemon: { pid: 1, name: 'caprock', cpu_pct: 1.2, mem_bytes: 1.4 * GB },
      hosts: { count: 4, mem_bytes: 0.4 * GB, cpu_pct: 0, orphans: 0, reapable: 0 },
      other_daemons_mem_bytes: 0, total_mem_bytes: 1.8 * GB, total_cpu_pct: 1.2,
    },
    disk: { total_bytes: 2.9 * GB, database_bytes: 2.6 * GB, wal_bytes: 0, pastes_bytes: 0.1 * GB, logs_bytes: 0.1 * GB,
      binaries_bytes: 0.1 * GB, other_bytes: 0, volume_free_bytes: 200 * GB, volume_total_bytes: 500 * GB },
    duplicates: { daemons: [], apps: [], other_install_holders: { count: 0, orphans: 0, exes: [] } },
    orphans: { scanned: true, at: Date.now(), count: 2, by_kind: { claude: 2 }, mem_bytes: 240 * MB, list },
    verdicts: [{ level: 'ok', code: 'ok', text: 'Nothing here looks wrong.' }],
  }
}

async function stubLoad(page: Page, front: string) {
  await page.routeWebSocket(/\/v1\/live/, (ws) => {
    const server = ws.connectToServer()
    server.onMessage((m) => {
      if (typeof m === 'string') {
        try {
          const t = (JSON.parse(m) as { type?: string }).type
          if (t === 'resources' || t === 'footprint') return
        } catch { /* not a frame: pass it on */ }
      }
      ws.send(m)
    })
    ws.onMessage((m) => server.send(m))
  })
  await page.route(/\/v1\/resources(\?.*)?$/, (r) => r.fulfill(json(resources(front))))
  await page.route(/\/v1\/footprint(\?.*)?$/, (r) => r.fulfill(json(footprint())))
  await page.route(/\/v1\/keepawake$/, (r) => r.fulfill(json({ mode: 'working', holding: true, working: 1, available: true })))
}

/** The strip's items and the card each opens. */
const ITEMS = [
  { name: 'This Mac', item: '[data-memory-bar]', card: '[data-memory-popover]' },
  { name: 'agent cpu/ram', item: '[data-session-load]', card: '[data-resource-popover]' },
  { name: 'caprock', item: '[data-caprock-load]', card: '[data-footprint-panel]' },
  { name: 'orphans chip', item: '[data-orphan-figure]', card: '[data-footprint-panel]' },
  { name: 'awake', item: '[data-keep-awake]', card: '[data-keep-awake-popover]' },
  { name: 'version', item: '[data-version]', card: '[data-version-panel]' },
]

test('every status-strip card opens right above the item clicked', async ({ app, page }) => {
  test.setTimeout(120_000)
  const alpha = app.session('alpha')
  await stubLoad(page, alpha.id)
  await page.setViewportSize({ width: 1280, height: 800 })
  await app.open()
  await app.row(alpha.name).first().click()
  await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${alpha.name}`), selected: true })).toBeVisible()
  const strip = page.locator('[data-status-strip]')
  await expect(strip.locator('[data-session-load]')).toBeVisible()
  await expect(strip.locator('[data-orphan-figure]')).toBeVisible()
  const vw = 1280

  for (const it of ITEMS) {
    const item = strip.locator(it.item).first()
    await expect(item, it.name).toBeVisible()
    await item.click()
    const card = page.locator(it.card)
    await expect(card, it.name).toBeVisible()
    // Placed before it paints; read once it has settled.
    await expect.poll(async () => (await card.boundingBox())?.width ?? 0, { message: it.name }).toBeGreaterThan(100)
    const c = (await card.boundingBox())!
    const i = (await item.boundingBox())!
    const at = `${it.name}: card ${Math.round(c.x)}..${Math.round(c.x + c.width)}, item ${Math.round(i.x)}..${Math.round(i.x + i.width)}`
    // Inside the window, 8px from either side.
    expect(c.x, at).toBeGreaterThanOrEqual(8 - 0.5)
    expect(c.x + c.width, at).toBeLessThanOrEqual(vw - 8 + 0.5)
    // Its left edge on the item's, or moved in exactly as far as the window's edge asks.
    const clamped = Math.abs(c.x + c.width - (vw - 8)) <= 1
    if (!clamped) expect(Math.abs(c.x - i.x), at).toBeLessThanOrEqual(1)
    else expect(c.x, at).toBeLessThanOrEqual(i.x + 0.5)
    // Just above the item: never over it, never far from it.
    expect(c.y + c.height, at).toBeLessThanOrEqual(i.y + 0.5)
    expect(c.y + c.height, at).toBeGreaterThanOrEqual(i.y - 14)
    await page.keyboard.press('Escape')
    await expect(card, it.name).toHaveCount(0)
  }

  // The memory card, the one the owner saw at the far right: its left edge
  // within the figure's span, not the window's right edge.
  await strip.locator('[data-memory-bar]').click()
  const mem = page.locator('[data-memory-popover]')
  await expect(mem).toBeVisible()
  const c = (await mem.boundingBox())!
  const i = (await strip.locator('[data-memory-bar]').boundingBox())!
  expect(c.x).toBeGreaterThanOrEqual(i.x - 0.5)
  expect(c.x).toBeLessThanOrEqual(i.x + i.width)
  await page.keyboard.press('Escape')
  await expect(mem).toHaveCount(0)
})

/**
 * The cards hang inside the strip, whose one line is `white-space: nowrap`;
 * a card inherited it, so the Free up confirmation's first sentence ran past
 * the card's right edge, clipped, and the panel's border met the card's
 * (owner, 2026-12-09, translated: "there's another border bug here").
 */
test('the free-up panel and every line in the strip cards fit their card', async ({ app, page }) => {
  test.setTimeout(120_000)
  const alpha = app.session('alpha')
  await stubLoad(page, alpha.id)
  await page.setViewportSize({ width: 1280, height: 800 })
  await app.open()
  await app.row(alpha.name).first().click()
  const strip = page.locator('[data-status-strip]')
  await expect(strip.locator('[data-orphan-figure]')).toBeVisible()

  /**
   * Nothing in the card reaches its border; the free-up panel and all in it
   * end inside the card's padding; no line of text is cut (a name truncated
   * on purpose carries an ellipsis). A close button's -mr-1 reaching into
   * the padding is by design.
   */
  const fits = (card: string) => page.evaluate((sel) => {
    const c = document.querySelector(sel) as HTMLElement
    const r = c.getBoundingClientRect()
    const cs = getComputedStyle(c)
    const border = r.right - parseFloat(cs.borderRightWidth) + 0.5
    const content = border - parseFloat(cs.paddingRight)
    const panel = c.querySelector('[data-free-up-confirm]')
    const bad: string[] = []
    for (const el of c.querySelectorAll<HTMLElement>('*')) {
      if (el.getClientRects().length === 0) continue
      const e = el.getBoundingClientRect()
      const what = `${el.tagName.toLowerCase()} "${(el.innerText ?? '').slice(0, 40)}"`
      const limit = panel && (el === panel || panel.contains(el)) ? content : border
      if (e.right > limit) bad.push(`${what} ends at ${Math.round(e.right)} past ${Math.round(limit)}`)
      const text = el.children.length === 0 && (el.textContent ?? '').trim() !== ''
      if ((text || el === panel) && getComputedStyle(el).textOverflow !== 'ellipsis' && el.clientWidth > 0 && el.scrollWidth > el.clientWidth + 1) {
        bad.push(`${what} clips: ${el.scrollWidth} > ${el.clientWidth}`)
      }
    }
    return { white: cs.whiteSpace, bad }
  }, card)

  for (const [item, card] of [['[data-memory-bar]', '[data-memory-popover]'], ['[data-caprock-load]', '[data-footprint-panel]']] as const) {
    await strip.locator(item).click()
    await expect(page.locator(card)).toBeVisible()
    const open = page.locator(card).locator('[data-free-up]')
    await expect(open, card).toBeVisible()
    await open.click()
    await expect(page.locator(card).locator('[data-free-up-confirm]'), card).toBeVisible()
    const f = await fits(card)
    expect(f.white, card).toBe('normal')
    expect(f.bad, card).toEqual([])
    await page.keyboard.press('Escape')
    await page.keyboard.press('Escape')
    await expect(page.locator(card)).toHaveCount(0)
  }
})
