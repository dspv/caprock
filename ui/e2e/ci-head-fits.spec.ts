/**
 * The unfolded CI block at the inspector's widths (owner, 2026-12-01: the
 * *PRs | Ring | By OS* switch was cut at the right edge, "By OS" clipped,
 * and *Nothing in flight · no releases here: work ships when it merges* lost
 * its end to an ellipsis). At 280 and 400 px, in each view, nothing in the
 * head passes the panel's edge — the switch goes under the age when it must —
 * and the quiet line is whole, on two lines if it needs them. GitHub is not
 * connected on the stand: the answers are stubbed at the page.
 */
import { expect, test } from './fixtures'

const now = Date.now()
const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })
// A repository that ships on merge with nothing in flight, read 25 minutes ago: the widest age.
const STATS = { connected: true, repo: 'cybrixcc/caprock-teams', fetched_at: now - 1_500_000, read_at: now - 1_500_000, prs: [],
  board: { cards: [], releases: [], flow: { counts: {}, days: 14, merged: 0, ttm_count: 0, release_lag_count: 0, cost_usd: 0 }, ships_by: 'merge' } }

test('the CI head and its quiet line fit the inspector at 280 and 400 px, in every view', async ({ app, page }) => {
  test.setTimeout(90_000)
  await page.route(/\/v1\/sessions\/[^/]+\/ci\/stats(\?fresh=1)?$/, (r) => r.fulfill(json(STATS)))
  await page.route(/\/v1\/sessions\/[^/]+\/prs$/, (r) => r.fulfill(json({ connected: true, fetched_at: Date.now(), prs: [] })))
  await page.addInitScript(() => {
    localStorage.setItem('caprock.app.cockpit-looks', JSON.stringify({ ci: 'full', release: 'compact', changes: 'compact', processes: 'compact', tasks: 'compact', now: 'compact' }))
    localStorage.setItem('caprock.cockpit.ciView', 'dots')
  })
  await app.open()
  const alpha = app.session('alpha')
  await app.openSession('alpha').catch(async () => { await app.row(alpha.name).first().click() })
  const inspector = page.getByRole('complementary', { name: 'Inspector' })
  const section = inspector.locator('section[aria-label="CI"]')
  await expect(section.locator('[data-cockpit-ci-quiet="merge"]')).toBeVisible()

  // Every drawn piece of the head and the quiet line ends inside the section.
  const outside = () => page.evaluate(() => {
    const sec = document.querySelector('section[aria-label="CI"]') as HTMLElement
    const edge = sec.getBoundingClientRect().right + 0.5
    const out: string[] = []
    for (const el of sec.querySelectorAll<HTMLElement>('[data-section-head] *, [data-cockpit-ci-quiet]')) {
      if (el.offsetWidth === 0) continue
      const r = el.getBoundingClientRect()
      if (r.right > edge) out.push(`"${(el.textContent ?? '').slice(0, 40)}" ends at ${Math.round(r.right)} > ${Math.round(edge)}`)
    }
    const q = sec.querySelector<HTMLElement>('[data-cockpit-ci-quiet]')
    if (q && q.scrollWidth > q.clientWidth + 0.5) out.push(`the quiet line is cut: ${q.scrollWidth} > ${q.clientWidth}`)
    return out
  })
  for (const view of ['dots', 'ring', 'grid']) {
    await section.locator(`[data-cockpit-ci-view="${view}"]`).click()
    await expect(section).toHaveAttribute('data-cockpit-ci', view)
    // 280 and 400 are the inspector's widths; 200 and 230 stand for the room the
    // app's own fonts and a classic scrollbar leave (the stand's headless
    // fonts are narrower: there the old head first passed the edge near 200).
    for (const w of [200, 230, 280, 400]) {
      await page.evaluate((px) => document.documentElement.style.setProperty('--app-inspector-w', `${px}px`), w)
      await page.waitForTimeout(250)
      expect(await outside(), `${view} at ${w}px`).toEqual([])
      // The widest age the head carries — a kept copy being read again — fits too.
      await page.evaluate(() => { (document.querySelector('section[aria-label="CI"] [data-cockpit-ci-age]') as HTMLElement).textContent = 'as of 59 min ago' })
      expect(await outside(), `${view} at ${w}px, the widest age`).toEqual([])
      // Each tab is whole: "By OS" is never clipped.
      for (const v of ['dots', 'ring', 'grid']) {
        const tab = section.locator(`[data-cockpit-ci-view="${v}"]`)
        expect(await tab.evaluate((el) => el.scrollWidth <= el.clientWidth + 0.5), `${v} tab at ${w}px`).toBe(true)
      }
      await expect(section.locator('[data-cockpit-ci-quiet]')).toHaveText('Nothing in flight · no releases here: work ships when it merges')
    }
  }
  await page.evaluate(() => document.documentElement.style.setProperty('--app-inspector-w', '324px'))
})
