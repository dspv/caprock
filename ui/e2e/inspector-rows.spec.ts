/**
 * The inspector's folded section rows at every inspector width (owner,
 * 2026-10-22): the Changes row read "511 files +35244 −7781 Review and co",
 * cut at the panel's edge. A row's summary now shortens — figures compacted,
 * *Review* for *Review and commit*, then fewer parts — and nothing in a
 * row's head reaches past the panel. The working tree is stubbed at the page
 * with the owner's figures; nothing is typed.
 */
import { expect, test } from './fixtures'

const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })

const files = Array.from({ length: 511 }, (_, i) => ({
  path: `internal/pkg${i % 40}/file_${i}.go`, status: 'modified', additions: i < 300 ? 117 : 1, deletions: i < 7 ? 1111 : 0, binary: false, patch: '',
}))
const add = files.reduce((n, f) => n + f.additions, 0)
const del = files.reduce((n, f) => n + f.deletions, 0)

test('folded section rows shorten their summaries and never reach past the inspector', async ({ app, page }) => {
  await page.route(/\/v1\/sessions\/[^/]+\/diff(\?|$)/, (r) => r.fulfill(json({ root: '/tmp/x', branch: 'feat/x', files, stat: '' })))
  await page.addInitScript(() => {
    localStorage.setItem('caprock.app.cockpit-looks', JSON.stringify({ tools: 'compact', changes: 'compact', processes: 'compact', now: 'compact', tasks: 'compact' }))
  })
  await app.open()
  await app.openSession('alpha').catch(async () => {
    const x = app.session('alpha')
    await app.row(x.name).first().click()
  })
  const changes = page.locator('[data-section-frame="changes"]')
  await expect(changes).toContainText(`511 files`)

  for (const w of [280, 300, 324, 360, 400, 460, 560]) {
    await page.evaluate((px) => document.documentElement.style.setProperty('--app-inspector-w', `${px}px`), w)
    await page.waitForTimeout(150)
    // Nothing visible in a section's head row ends past the head itself.
    const over = await page.evaluate(() => {
      const out: string[] = []
      for (const frame of document.querySelectorAll('[data-section-frame]')) {
        const head = (frame.querySelector('[data-section-head], [data-look="compact"], section > div') ?? frame) as HTMLElement
        const edge = head.getBoundingClientRect().right + 0.5
        for (const el of head.querySelectorAll<HTMLElement>('span, button, h4')) {
          if (el.closest('.invisible') || el.offsetWidth === 0) continue
          const r = el.getBoundingClientRect()
          if (r.right > edge) out.push(`${frame.getAttribute('data-section-frame')}: "${el.textContent}" ends at ${Math.round(r.right)} > ${Math.round(edge)}`)
        }
      }
      return out
    })
    expect(over, `inspector at ${w}px`).toEqual([])
    const shown = await changes.locator('[data-fit-summary] > :not(.invisible)').textContent().catch(() => '')
    const want = w >= 400 ? `511 files +${add} −${del}Review and commit` : w >= 324 ? '511 files +35.3k −7.8kReview' : undefined
    if (want) expect(shown, `Changes at ${w}px`).toBe(want)
  }

  // The grip shows on the section under the pointer, or a focused one, only.
  await page.evaluate(() => document.documentElement.style.removeProperty('--app-inspector-w'))
  const grips = page.locator('[data-section-grip]')
  const opaque = () => grips.evaluateAll((els) => els.filter((e) => getComputedStyle(e).opacity !== '0').map((e) => e.getAttribute('data-section-grip')))
  await page.mouse.move(600, 300)
  await expect.poll(opaque).toEqual([])
  await page.locator('[data-section-frame="now"]').hover()
  await expect.poll(opaque).toEqual(['now'])
  await page.locator('[data-section-frame="changes"]').hover()
  await expect.poll(opaque).toEqual(['changes'])
})

// Owner's screenshot, 2026-12-26: the Recent tools heading broke in two,
// *1 / failed* and *2,640 this / session*.
test('the Recent tools heading stays on one line at every inspector width', async ({ app, page }) => {
  const at = (ago: number) => new Date(Date.now() - ago).toISOString()
  await page.route(/\/v1\/sessions\/[^/]+\/events\?/, (r) => r.fulfill(json([
    { id: 1, ts: at(60_000), kind: 'tool.pre', tool: 'Bash', payload: { tool_use_id: 't1', tool_input: { command: 'go test ./...' } } },
    { id: 2, ts: at(58_000), kind: 'tool.post', tool: 'Bash', payload: { tool_use_id: 't1', is_error: true } },
  ])))
  await page.route(/\/v1\/sessions(\/[^/?]+)?(\?[^/]*)?$/, async (r) => {
    if (r.request().method() !== 'GET') return r.fallback()
    const res = await r.fetch()
    const body = await res.json() as unknown
    const busy = (s: { stats?: { tool_calls?: number } }) => { if (s?.stats) s.stats.tool_calls = 2640 }
    if (Array.isArray(body)) body.forEach(busy)
    else busy(body as object)
    await r.fulfill({ response: res, json: body })
  })
  await app.open()
  await app.openSession('alpha').catch(async () => {
    await app.row(app.session('alpha').name).first().click()
  })
  const head = page.locator('[data-section-frame="tools"] section > div').first()
  await expect(head.locator('[data-tools-failed]')).toHaveText('1 failed')
  await expect(head.locator('[data-tools-total]')).toHaveText('2,640 calls')
  for (const w of [280, 300, 324, 360, 460]) {
    await page.evaluate((px) => document.documentElement.style.setProperty('--app-inspector-w', `${px}px`), w)
    await page.waitForTimeout(150)
    const m = await head.evaluate((el) => {
      const total = el.querySelector<HTMLElement>('[data-tools-total]')!
      return { h: el.getBoundingClientRect().height, cut: total.scrollWidth > total.clientWidth, over: total.getBoundingClientRect().right > el.getBoundingClientRect().right + 0.5 }
    })
    expect(m.h, `one line at ${w}px`).toBeLessThanOrEqual(24)
    expect({ cut: m.cut, over: m.over }, `whole at ${w}px`).toEqual({ cut: false, over: false })
  }
  if (process.env.CAPROCK_SHOTS_DIR) {
    await page.evaluate(() => document.documentElement.style.removeProperty('--app-inspector-w'))
    await page.locator('[data-section-frame="tools"]').screenshot({ path: `${process.env.CAPROCK_SHOTS_DIR}/tools-heading.png` })
  }
})
