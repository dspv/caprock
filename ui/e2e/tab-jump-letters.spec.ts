/**
 * Past ⌘1–9 (owner, 2026-12-16: 10–20 sessions open, the rest had no key).
 * Twelve tabs of fake-claude sessions: ⇧⌘Space (Ctrl+Shift+Space off macOS)
 * shows a letter on every tab in the strip and on its sidebar row, the letter
 * brings that tab to the front and never reaches the terminal, Esc puts them
 * away; "+3 ▾" lists the three tabs ⌘1–9 miss and a click switches; "1
 * waiting · ⌘J" appears with a waiting session and jumps to it. Pressed as
 * each OS spells the chord (rule 12), with the page told it runs there.
 */
import { expect, shellIds, stopAgent, test } from './fixtures'

const PLATFORMS = [
  { platform: 'MacIntel', chord: 'Meta+Shift+Space', j: '⌘J' },
  { platform: 'Win32', chord: 'Control+Shift+Space', j: 'Ctrl+Shift+J' },
  { platform: 'Linux x86_64', chord: 'Control+Shift+Space', j: 'Ctrl+Shift+J' },
]

for (const { platform, chord, j } of PLATFORMS) {
  test(`jump letters, the +3 list and the waiting chip with twelve tabs on ${platform}`, async ({ app, page }) => {
    test.setTimeout(120_000)
    await page.addInitScript((p) => { Object.defineProperty(Navigator.prototype, 'platform', { get: () => p, configurable: true }) }, platform)
    // Wide enough that no tab is cut off: the list is then exactly the
    // three tabs with no digit.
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
      // "jump 09" (the eleventh tab, no digit) waits on you.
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
      // The three rows with no digit name their letter, and nothing else does.
      const jumpKeys = app.sidebar.locator('[data-open-section] [data-row-key-jump]')
      await expect(jumpKeys).toHaveCount(3)
      await expect(app.sidebar.locator('[data-open-section] [data-row-key-digit]')).toHaveCount(9)
      const letter = (await jumpKeys.first().getAttribute('data-row-key-jump'))!
      await expect(jumpKeys.first()).toHaveText(`${platform === 'MacIntel' ? '⇧⌘␣' : 'Ctrl+Shift+Space'} ${letter.toUpperCase()}`)
      if (process.env.SHOT && platform === 'MacIntel') await app.sidebar.screenshot({ path: `${process.env.SHOT}/jumpkeys.png` })

      // The letters: none at rest; the chord shows one on every tab and row.
      const stripLetters = app.tabs.locator('[data-jump-letter]')
      const rowLetters = app.sidebar.locator('[data-jump-letter]')
      await expect(stripLetters).toHaveCount(0)
      await page.keyboard.press(chord)
      await expect(stripLetters).toHaveCount(12)
      await expect(rowLetters.first()).toBeVisible()
      // Home row first, in the order the tabs opened.
      expect(await stripLetters.evaluateAll((els) => els.map((e) => e.getAttribute('data-jump-letter')))).toEqual([...'asdfghjklewr'])
      const row05 = app.row('jump 05').first().locator('xpath=..').locator('[data-jump-letter]')
      await expect(row05).toHaveText('J')
      // Every keydown that gets past the window's capture listeners, where
      // the app takes its keys: the terminal's textarea is further in.
      await page.evaluate(() => {
        const w = window as unknown as { __leaked: string[] }
        w.__leaked = []
        document.addEventListener('keydown', (e) => { w.__leaked.push(e.key) }, true)
      })
      await page.keyboard.press('j')
      await expect(app.tabs.getByRole('tab', { name: /^jump 05/, selected: true })).toBeVisible()
      await expect(stripLetters).toHaveCount(0)
      // The j was the letters', never the terminal's.
      expect(await page.evaluate(() => (window as unknown as { __leaked: string[] }).__leaked)).toEqual([])

      // Esc, and any other key, put them away and change nothing.
      await page.keyboard.press(chord)
      await expect(stripLetters).toHaveCount(12)
      await page.keyboard.press('Escape')
      await expect(stripLetters).toHaveCount(0)
      await page.keyboard.press(chord)
      await expect(stripLetters).toHaveCount(12)
      await page.keyboard.press('Digit7')
      await expect(stripLetters).toHaveCount(0)
      await expect(app.tabs.getByRole('tab', { name: /^jump 05/, selected: true })).toBeVisible()
      // The chord again puts them away too.
      await page.keyboard.press(chord)
      await expect(stripLetters).toHaveCount(12)
      await page.keyboard.press(chord)
      await expect(stripLetters).toHaveCount(0)

      // +3: the ninth to eleventh tabs (⌘9 is the last); the waiting one first.
      const more = page.locator('[data-tab-overflow]')
      await expect(more).toHaveText(/\+3/)
      // The session list has said "jump 09" waits (the chip counts it) before the list is read.
      await expect(page.locator('[data-waiting-chip]')).toBeVisible()
      await more.click()
      const items = page.getByRole('menu', { name: 'More tabs' }).getByRole('menuitem')
      await expect(items).toHaveCount(3)
      await expect(items.first()).toContainText('jump 09')
      expect(await items.allTextContents()).toEqual([
        expect.stringContaining('jump 09'), expect.stringContaining('jump 07'), expect.stringContaining('jump 08'),
      ])
      await items.filter({ hasText: 'jump 08' }).click()
      await expect(app.tabs.getByRole('tab', { name: /^jump 08/, selected: true })).toBeVisible()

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
