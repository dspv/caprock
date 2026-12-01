/**
 * The 2nd Brain screen with the recent window (ADR-063, amended 2026-12-01):
 * the owner's machine had about 6,462 unread sessions and the daily limit
 * never reached the end. Only the last 14 days are read now; the older ones
 * are one quiet line, never a warning, with *Read them too* — remembered as
 * `read_older` through PUT /v1/brain/settings.
 *
 * - Up to date in the window: the status line says *Up to date*, no problem
 *   box, no bar, and the old count is not in the status line.
 * - The line says *6,462 older sessions not read · Read them too*; the click
 *   sends `{read_older: true}` and the line turns into *Also reading …,
 *   newest first · Only recent ones*, which sends `{read_older: false}`.
 * - At a phone's width the line stays inside the page.
 */
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })
const DAY = 86_400_000

/** A brain whose window is read, with 6,462 older sessions left; `sent` collects the settings PUTs. */
async function brain(page: Page, sent: Record<string, unknown>[]) {
  const now = Date.now()
  let readOlder = false
  const auto = () => ({
    chosen: true, on: true, enabled: true, claude_found: true, reader: 'claude', reader_found: true, model: 'haiku',
    daily_tokens: 300_000, spent: 40_000, running: false, stage: readOlder ? 'waiting' : 'up_to_date',
    pending: readOlder ? 200 : 0, window_days: 14, read_older: readOlder, older: 6462,
    since: now - 90 * DAY, backfill_since: now - 120 * DAY, last_read: now - 60_000, new_today: 2, topics: 3, links: 4,
    build: { from: readOlder ? now - 120 * DAY : now - 14 * DAY, sessions: readOlder ? 240 : 40, read: 40, memories: 12, truncated: readOlder, sources: [] },
    recent: [], exclude: [],
  })
  const nodes = Array.from({ length: 6 }, (_, i) => ({
    id: i + 1, kind: 'decision', title: `Memory ${i + 1}`, summary: '', source: { project: 'acme-api' },
    manual: false, pinned: false, created_at: now - i * 60_000, updated_at: now - i * 60_000,
  }))
  await page.route(/\/v1\/brain(\?.*)?$/, (r) => r.fulfill(json({ nodes, edges: [], total: nodes.length })))
  await page.route(/\/v1\/brain\/handoff(\?.*)?$/, (r) => r.fulfill(json({ project: '', decisions: [], memories: [], max: 5, budget: 700, decisions_max: 5, decisions_budget: 700 })))
  await page.route(/\/v1\/brain\/status(\?.*)?$/, (r) => r.fulfill(json({ memories: 6, manual: 0, projects: [], auto: auto() })))
  await page.route(/\/v1\/brain\/settings$/, async (r) => {
    const body = r.request().postDataJSON() as Record<string, unknown>
    sent.push(body)
    if (typeof body.read_older === 'boolean') readOlder = body.read_older
    await r.fulfill(json(auto()))
  })
}

test('only the recent window counts; the older sessions are one quiet line with Read them too, remembered', async ({ app, page }) => {
  const sent: Record<string, unknown>[] = []
  await brain(page, sent)
  await page.goto(`${app.stand.pageURL}/#/brain`)
  await expect(page.locator('[data-brain-state]')).toHaveText('Up to date')
  await expect(page.locator('[data-brain-problem]')).toHaveCount(0)
  await expect(page.getByRole('progressbar', { name: 'Build progress' })).toHaveCount(0)
  await expect(page.locator('[data-brain-state-detail]')).not.toContainText('6,462')

  const line = page.locator('[data-brain-older]')
  await expect(line).toHaveAttribute('data-brain-older', 'off')
  await expect(line.locator('[data-brain-older-text]')).toHaveText('6,462 older sessions not read')
  // Calm: the muted text colour, not the warning one.
  const colors = await line.evaluate((el) => {
    const probe = document.createElement('span')
    probe.className = 'text-warn'
    document.body.append(probe)
    const warn = getComputedStyle(probe).color
    probe.remove()
    return { line: getComputedStyle(el).color, warn }
  })
  expect(colors.line).not.toBe(colors.warn)
  await page.screenshot({ path: test.info().outputPath('brain-older-off.png') })

  await line.getByRole('button', { name: 'Read them too' }).click()
  await expect.poll(() => sent).toContainEqual({ read_older: true })
  await expect(line).toHaveAttribute('data-brain-older', 'on')
  await expect(line.locator('[data-brain-older-text]')).toHaveText('Also reading 6,462 older sessions, newest first')
  await page.screenshot({ path: test.info().outputPath('brain-older-on.png') })

  await line.getByRole('button', { name: 'Only recent ones' }).click()
  await expect.poll(() => sent.at(-1)).toEqual({ read_older: false })
  await expect(line).toHaveAttribute('data-brain-older', 'off')
})

test('at a phone’s width the older line stays inside the page', async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await brain(page, [])
  await page.goto(`${app.stand.pageURL}/#/brain`)
  const line = page.locator('[data-brain-older]')
  await expect(line).toBeVisible()
  const box = (await line.boundingBox())!
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(390 + 0.5)
  for (const el of [line.locator('[data-brain-older-text]'), line.getByRole('button', { name: 'Read them too' })]) {
    const b = (await el.boundingBox())!
    expect(b.x + b.width, 'nothing of the line is cut at the edge').toBeLessThanOrEqual(390 + 0.5)
  }
})
