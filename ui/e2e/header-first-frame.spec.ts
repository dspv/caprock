import { expect, test } from './fixtures'

// The phone's home hides this header, so nothing in it has a width there.
// Opening the full dashboard must lay it out before it is drawn: measured a
// frame later, its menu and tools were painted over each other and past the
// screen's edge (2026-12-18).
test('the dashboard header fits a phone from the first frame it is drawn', async ({ app, page }) => {
  app.session('alpha')
  await page.setViewportSize({ width: 360, height: 900 })
  await page.goto(`${app.stand.pageURL}/#/`)
  await expect(page.getByRole('region', { name: 'Continue', exact: true })).toBeVisible()
  await expect(page.locator('[data-shell-header][data-layout]')).toBeHidden()
  const first = await page.evaluate(() => new Promise<{ layout?: string; right: number }>((done) => {
    const h = document.querySelector<HTMLElement>('[data-shell-header][data-layout]')!
    // Runs once the change that shows it is committed, before any frame.
    const seen = new MutationObserver(() => {
      if (h.offsetWidth === 0) return
      seen.disconnect()
      done({ layout: h.dataset.layout, right: Math.max(...[...h.querySelectorAll('a, button')].map((e) => e.getBoundingClientRect().right)) })
    })
    seen.observe(h, { attributes: true })
    location.hash = '#/home'
  }))
  expect(first.layout).toBe('stacked')
  expect(first.right).toBeLessThanOrEqual(360.5)
})
