/**
 * The dashboard's top menu at every width (owner, 2026-12-16, translated:
 * "the top menu is very big … on the phone it wraps to almost three rows …
 * on the computer it looks very asymmetric"; .ai/04-ui.md § The dashboard's
 * menu). In the browser at 390, 768, 1100 and 1440px and in the desktop app
 * at 768, 1100 and 1440px, on a page named in the row, a page under More and
 * a page with no item: the menu is one row (every pill on one line), every
 * pill is whole and inside the window (a clip test, not only "no sideways
 * scroll": a pill cut by its row would pass that), the page does not scroll
 * sideways, exactly one item is current, and More opens on what is not in
 * the row and leads there. Each width runs again with every letter of the
 * menu widened by 0.5px: the fold is measured, not guessed from a
 * breakpoint, so wider fonts on Windows or Linux fold one more item into
 * More instead of wrapping. None of this shows in jsdom.
 */
import { expect, test } from './fixtures'
import type { Page } from '@playwright/test'

/** An admin key's module, so More holds one as the owner's does (Ops). */
async function withModule(page: Page): Promise<void> {
  await page.route('**/v1/admin', (r) => r.fulfill({
    status: 200, contentType: 'application/json',
    body: JSON.stringify({ admin: true, installed: [{ id: 'ops', name: 'Ops', url: '/x/ops/' }] }),
  }))
}

/** Where the menu's pills are, and whether anything is cut, wrapped or off the page. */
async function measure(page: Page) {
  return page.evaluate(() => {
    const header = document.querySelector<HTMLElement>('header[data-shell-header]')!
    const nav = header.querySelector<HTMLElement>('nav[data-dash-nav]')!
    const pills = [...nav.querySelectorAll<HTMLElement>('[data-nav-item], [data-nav-more]')]
    const vw = document.documentElement.clientWidth
    const rects = pills.map((p) => {
      const r = p.getBoundingClientRect()
      return { text: p.textContent ?? '', top: Math.round(r.top), left: r.left, right: r.right, cut: p.scrollWidth > p.clientWidth + 0.5 }
    })
    return {
      rects,
      vw,
      scrollW: document.documentElement.scrollWidth,
      // Anything of the header past the window's edge, seen or not (the measuring copy included).
      past: [...header.querySelectorAll('*')].filter((e) => e.getBoundingClientRect().width > 0 && e.getBoundingClientRect().right > vw + 0.5)
        .slice(0, 5).map((e) => `${e.tagName}.${String(e.className).slice(0, 40)}`),
      current: [...header.querySelectorAll('[aria-current="page"]')].map((e) => e.textContent ?? ''),
      layout: header.dataset.layout,
    }
  })
}

const PAGES = [
  { hash: '#/cost', current: 'Cost' },
  { hash: '#/history', current: 'Lifetime' },
  { hash: '#/brain', current: '2nd Brain' },
]

for (const where of ['browser', 'app'] as const) {
  for (const width of where === 'app' ? [768, 1100, 1440] : [390, 768, 1100, 1440]) {
    for (const wide of [false, true]) {
      test(`in the ${where} at ${width}px${wide ? ' with letters widened by 0.5px' : ''} the menu is one row, whole, one item current`, async ({ page, stand }) => {
        test.setTimeout(60_000)
        await withModule(page)
        if (wide) await page.addInitScript(() => {
          document.addEventListener('DOMContentLoaded', () => {
            const st = document.createElement('style')
            st.textContent = '[data-dash-nav] * { letter-spacing: 0.5px; }'
            document.head.append(st)
          })
        })
        await page.setViewportSize({ width, height: 800 })
        for (const p of PAGES) {
          await page.goto(`${stand.pageURL}/${where === 'app' ? '?app=1' : ''}${p.hash}`)
          const nav = page.locator('header[data-shell-header] nav[data-dash-nav]')
          await expect(nav).toBeVisible()
          await page.evaluate(() => document.fonts.ready.then(() => undefined))
          // The current item, named in the row or by More.
          await expect(nav.locator('[aria-current="page"]')).toContainText(p.current)
          const m = await measure(page)
          const label = `${where} ${width}px ${p.hash}${wide ? ' wide' : ''}`
          expect(m.rects.length, label).toBeGreaterThanOrEqual(2)
          // One row: every pill on the same line.
          expect(new Set(m.rects.map((r) => r.top)).size, `${label}: pills on more than one line ${JSON.stringify(m.rects)}`).toBe(1)
          // Whole and inside the window.
          for (const r of m.rects) {
            expect(r.cut, `${label}: "${r.text}" is cut`).toBe(false)
            expect(r.left, `${label}: "${r.text}" starts off the window`).toBeGreaterThanOrEqual(0)
            expect(r.right, `${label}: "${r.text}" ends off the window`).toBeLessThanOrEqual(m.vw)
          }
          expect(m.scrollW, `${label}: the page scrolls sideways`).toBeLessThanOrEqual(m.vw)
          expect(m.past, `${label}: past the window's edge`).toEqual([])
          expect(m.current, label).toEqual([expect.stringContaining(p.current)])
          // Home is always the first pill: the way back.
          expect(m.rects[0]?.text, label).toBe('Home')
        }

        // More holds Week (never in the row) and leads there; then it is Week.
        const more = page.locator('[data-nav-more]')
        await more.click()
        const menu = page.getByRole('menu', { name: 'More pages' })
        await expect(menu).toBeVisible()
        await expect(menu.getByRole('menuitem', { name: 'Ops' })).toBeVisible()
        const box = await menu.boundingBox()
        expect(box!.x, 'the menu starts inside the window').toBeGreaterThanOrEqual(0)
        expect(box!.x + box!.width, 'the menu ends inside the window').toBeLessThanOrEqual(width)
        await menu.getByRole('menuitem', { name: 'Week' }).click()
        await expect(page).toHaveURL(/#\/week/)
        await expect(menu).toBeHidden()
        await expect(more).toHaveAttribute('aria-current', 'page')
        await expect(more).toContainText('Week')
      })
    }
  }
}

test('Escape closes More and gives the focus back to it', async ({ page, stand }) => {
  await page.setViewportSize({ width: 1440, height: 800 })
  await page.goto(`${stand.pageURL}/#/cost`)
  const more = page.locator('[data-nav-more]')
  await more.click()
  const menu = page.getByRole('menu', { name: 'More pages' })
  await expect(menu).toBeVisible()
  // The first page under More takes the focus; the arrows move it.
  await expect(menu.getByRole('menuitem').first()).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(menu.getByRole('menuitem').nth(1)).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(menu).toBeHidden()
  await expect(more).toBeFocused()
})
