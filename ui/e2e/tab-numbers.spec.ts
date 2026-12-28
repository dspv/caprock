/**
 * More than nine tabs from the keyboard (owner, 2026-12-28; letters on
 * ⇧⌘Space before). Twelve tabs of fake-claude sessions: every sidebar row and
 * tab shows its number, ⌘1 then 0 or 2 brings the tenth or the twelfth
 * (Ctrl+Shift off macOS), nothing of it reaches the terminal, ⌘0 alone is
 * still the Dashboard; "+N ▾" lists the tabs the strip's end cuts off and a
 * click switches; "1 waiting · ⌘J" jumps to the waiting one. Pressed as each
 * OS spells the chord (rule 12), with the page told it runs there. The page's
 * clock is held while a number is typed, so a slow machine types it as fast
 * as a hand.
 */
import { expect, shellIds, stopAgent, test } from './fixtures'

const PLATFORMS = [
  { platform: 'MacIntel', mod: 'Meta', key: '⌘', j: '⌘J' },
  { platform: 'Win32', mod: 'Control+Shift', key: 'Ctrl+Shift+', j: 'Ctrl+Shift+J' },
  { platform: 'Linux x86_64', mod: 'Control+Shift', key: 'Ctrl+Shift+', j: 'Ctrl+Shift+J' },
]

for (const { platform, mod, key, j } of PLATFORMS) {
  test(`typed tab numbers, the +N list and the waiting chip with twelve tabs on ${platform}`, async ({ app, page }) => {
    test.setTimeout(120_000)
    await page.addInitScript((p) => { Object.defineProperty(Navigator.prototype, 'platform', { get: () => p, configurable: true }) }, platform)
    // Wide enough that no tab is cut off.
    await page.setViewportSize({ width: 2600, height: 900 })
    const daemon = app.stand.daemonURL
    const shellsBefore = new Set(await shellIds(daemon))
    const started: string[] = []
    try {
      // Ten more agents in alpha's folder, named so their rows are found.
      const alpha = app.session('alpha')
      const names: string[] = []
      for (let i = 1; i <= 10; i++) {
        const r = await fetch(`${daemon}/v1/agents`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ cwd: alpha.cwd }) })
        const body = await r.json() as { session_id?: string }
        expect(r.ok && body.session_id, `spawn ${i}`).toBeTruthy()
        started.push(body.session_id!)
        const name = `jump ${String(i).padStart(2, '0')}`
        await fetch(`${daemon}/v1/sessions/${body.session_id}/name`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }) })
        names.push(name)
      }
      // "jump 09" (the eleventh tab) waits on you.
      const waitingId = started[8]!
      await page.route(/\/v1\/sessions(\?|$)/, async (r) => {
        const headers = { ...r.request().headers() }
        delete headers['if-none-match']
        const res = await r.fetch({ headers })
        const body = await res.json()
        const mark = (x: Record<string, unknown>) => x.session_id === waitingId
          ? { ...x, activity: { ...(x.activity as object), health: 'waiting-on-you', at: new Date().toISOString() } }
          : x
        await r.fulfill({ response: res, json: Array.isArray(body) ? body.map(mark) : { ...body, items: (body.items ?? []).map(mark) } })
      })
      await app.open()

      const all = [app.session('alpha').name, app.session('beta').name, ...names]
      for (const n of all) {
        await app.row(n).first().click()
        await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${n}`), selected: true })).toBeVisible()
      }
      await expect(app.tabs.getByRole('tab')).toHaveCount(12)

      // Every row and tab says its number, the ones past nine too.
      const rowKeys = app.sidebar.locator('[data-tab-row] kbd')
      await expect(rowKeys).toHaveText(all.map((_, i) => `${key}${i + 1}`))
      await expect(app.tabs.locator('[data-tab-key]')).toHaveText(all.map((_, i) => `${key}${i + 1}`))
      if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}/tabnumbers-${platform.split(' ')[0]}.png`, clip: { x: 0, y: 0, width: 1300, height: 900 } })

      // Every keydown that gets past the window's capture listeners, where
      // the app takes its keys: the terminal's textarea is further in.
      await page.evaluate(() => {
        const w = window as unknown as { __leaked: string[] }
        w.__leaked = []
        document.addEventListener('keydown', (e) => { if (/^Digit/.test(e.code)) w.__leaked.push(e.code) }, true)
      })
      const front = (name: string) => expect(app.tabs.getByRole('tab', { name: new RegExp(`^${name}`), selected: true })).toBeVisible()
      let now = Date.now()
      const later = async () => { now += 5_000; await page.clock.setFixedTime(now) }
      await later()
      await page.keyboard.press(`${mod}+Digit1`)
      await front(all[0]!)
      await page.keyboard.press(`${mod}+Digit0`)
      await front('jump 08')
      await later()
      await page.keyboard.press(`${mod}+Digit1`)
      await page.keyboard.press(`${mod}+Digit2`)
      await front('jump 10')
      // Ninth is ninth, not the last.
      await later()
      await page.keyboard.press(`${mod}+Digit9`)
      await front('jump 07')
      // Two presses apart are two tabs.
      await later()
      await page.keyboard.press(`${mod}+Digit1`)
      await later()
      await page.keyboard.press(`${mod}+Digit2`)
      await front(all[1]!)
      expect(await page.evaluate(() => (window as unknown as { __leaked: string[] }).__leaked)).toEqual([])
      // ⌘0 on its own is the Dashboard.
      await later()
      await page.keyboard.press(`${mod}+Digit0`)
      await expect(page).toHaveURL(/#\/(?!app)/)

      // Narrower, the strip's end cuts tabs off: the waiting one is first.
      const more = page.locator('[data-tab-overflow]')
      await expect(more).toHaveCount(0)
      await page.setViewportSize({ width: 1300, height: 900 })
      await later()
      await page.keyboard.press(`${mod}+Digit1`)
      await front(all[0]!)
      // The session list has said "jump 09" waits (the chip counts it) before the list is read.
      await expect(page.locator('[data-waiting-chip]')).toBeVisible()
      await more.click()
      const items = page.getByRole('menu', { name: 'More tabs' }).getByRole('menuitem')
      await expect(items.first()).toContainText('jump 09')
      await expect(items.first().locator('kbd')).toHaveText(`${key}11`)
      await items.filter({ hasText: 'jump 10' }).click()
      await front('jump 10')

      // One waiting: the chip says so with ⌘J as this OS spells it, and jumps there.
      const chip = page.locator('[data-waiting-chip]')
      await expect(chip).toHaveText(new RegExp(`1 waiting.*${j.replace(/\+/g, '\\+')}`))
      await chip.click()
      await expect(app.tabs.getByRole('tab', { name: /^jump 09/, selected: true })).toBeVisible()
    } finally {
      // Closed first, so no tab turns an ended agent into a shell; then
      // every agent and shell this test started is stopped (rule 7).
      await page.close()
      for (const id of started) await stopAgent(daemon, id)
      for (const id of await shellIds(daemon)) if (!shellsBefore.has(id)) await stopAgent(daemon, id)
    }
  })
}
