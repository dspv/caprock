/**
 * The keys of the question before closing a working agent's tab (owner,
 * 2026-12-01, translated: "noticeable keyboard shortcuts"): ↩ (Enter) keeps
 * it running, ⌘⌫ (Ctrl+Backspace off macOS) stops it, Esc cancels. Each run
 * starts an agent of its own on the sandboxed stand, says it is working,
 * opens the question from the tab's ×, reads the key chips as that OS spells
 * them, checks nothing in the sheet runs over at the desktop width and at a
 * phone's 390px, then presses the key and checks what became of the agent.
 */
import type { Page } from '@playwright/test'
import { expect, stopAgent, test, type App } from './fixtures'

/** The fake claude never answers, so the daemon calls it idle: the page is told it is working. */
async function sayWorking(page: Page, id: string): Promise<void> {
  await page.route((u) => u.pathname === '/v1/sessions' || u.pathname.startsWith('/v1/sessions/'), async (route) => {
    const r = await route.fetch()
    if (!(r.headers()['content-type'] ?? '').includes('json')) { await route.fulfill({ response: r }); return }
    const body = await r.json() as unknown
    const walk = (v: unknown): void => {
      if (Array.isArray(v)) { v.forEach(walk); return }
      if (!v || typeof v !== 'object') return
      const o = v as Record<string, unknown>
      if (o.session_id === id && o.activity && typeof o.activity === 'object') (o.activity as Record<string, unknown>).health = 'working'
      Object.values(o).forEach(walk)
    }
    walk(body)
    await route.fulfill({ response: r, json: body })
  })
}

/** An agent of this test's own, named, so ending it leaves the stand's sessions alone. */
async function startAgent(app: App, name: string): Promise<string> {
  const r = await fetch(`${app.stand.daemonURL}/v1/agents`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ cwd: app.session('beta').cwd }) })
  const { session_id: id } = await r.json() as { session_id: string }
  expect(r.ok && id, 'spawn').toBeTruthy()
  await fetch(`${app.stand.daemonURL}/v1/sessions/${id}/name`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }) })
  return id
}

async function status(app: App, id: string): Promise<string | undefined> {
  return ((await (await fetch(`${app.stand.daemonURL}/v1/sessions/${id}`)).json()) as { status?: string }).status
}

/** What in the sheet runs over: the page sideways, the sheet past the window, or a button past its own box. */
async function overflow(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const out: string[] = []
    const w = document.documentElement.clientWidth
    if (document.documentElement.scrollWidth > w) out.push(`page ${document.documentElement.scrollWidth} > ${w}`)
    const sheet = document.querySelector('[role="dialog"]')
    if (!sheet) return ['no sheet']
    const r = sheet.getBoundingClientRect()
    if (r.left < 0 || r.right > w) out.push(`sheet ${r.left}–${r.right} outside 0–${w}`)
    for (const el of sheet.querySelectorAll<HTMLElement>('button, p, kbd')) {
      if (el.scrollWidth > el.clientWidth + 1) out.push(`${el.tagName} "${el.textContent}" ${el.scrollWidth} > ${el.clientWidth}`)
      const b = el.getBoundingClientRect()
      if (b.right > r.right + 0.5 || b.left < r.left - 0.5) out.push(`${el.tagName} "${el.textContent}" outside the sheet`)
    }
    return out
  })
}

const QUESTION = "Close an agent's tab"
const SAVED = 'Closed. The conversation is saved — reopen it from History or the sidebar.'

// `name` is matched as a pattern (App.row, the tab): letters, digits and spaces only.
const RUNS = [
  { name: 'e2e close keys keep', platform: 'MacIntel', press: 'Enter', outcome: 'kept', keep: '↩', stop: '⌘⌫' },
  { name: 'e2e close keys stop win', platform: 'Win32', press: 'Control+Backspace', outcome: 'stopped', keep: 'Enter', stop: 'Ctrl+Backspace' },
  { name: 'e2e close keys stop mac', platform: 'MacIntel', press: 'Meta+Backspace', outcome: 'stopped', keep: '↩', stop: '⌘⌫' },
] as const

for (const run of RUNS) {
  test(`on ${run.platform}, ${run.press} in the question before closing a working agent’s tab: ${run.outcome}`, async ({ app, page }) => {
    const name = run.name
    const id = await startAgent(app, name)
    try {
      await page.addInitScript((p) => {
        Object.defineProperty(Navigator.prototype, 'platform', { get: () => p, configurable: true })
        // Settings → Agents → Closing a tab as a fresh install has it: ask, about a working agent only.
        try {
          localStorage.removeItem('caprock.app.agent-close')
          localStorage.removeItem('caprock.app.agent-close-always-ask')
        } catch { /* no storage */ }
      }, run.platform)
      await sayWorking(page, id)
      await app.open()
      await app.row(name).first().click()
      const tab = app.tabs.getByRole('tab', { name: new RegExp(`^${name}`) })
      await expect(tab).toHaveAttribute('aria-selected', 'true')
      await app.waitTerm(id, 'fake-claude ready')

      const sheet = page.getByRole('dialog', { name: QUESTION })
      await tab.getByRole('button', { name: /^Close/ }).click()
      await expect(sheet).toBeVisible()
      await expect(sheet.getByText(`“${name}” is still working.`)).toBeVisible()
      const keep = sheet.getByRole('button', { name: 'Keep it running' })
      const stop = sheet.getByRole('button', { name: 'Stop it' })
      await expect(keep).toBeFocused()
      await expect(keep.locator('[data-key-chip]')).toHaveText(run.keep)
      await expect(stop.locator('[data-key-chip]')).toHaveText(run.stop)
      await expect(sheet.locator('[data-sheet-close-key] [data-key-chip]')).toHaveText('Esc')
      await expect(keep).toHaveAccessibleDescription('It works on in the background.')
      await expect(stop).toHaveAccessibleDescription('Continue later from History.')
      expect(await overflow(page), 'at 1440px').toEqual([])

      // A phone's width: the buttons stack, the chips still fit.
      await page.setViewportSize({ width: 390, height: 844 })
      await expect(sheet).toBeVisible()
      expect(await overflow(page), 'at 390px').toEqual([])
      await page.setViewportSize({ width: 1440, height: 900 })

      await expect(keep).toBeFocused()
      await page.keyboard.press(run.press)
      await expect(sheet).toHaveCount(0)
      await expect(tab).toHaveCount(0)
      if (run.outcome === 'kept') {
        // Only the tab went: the agent works on, and no toast says it ended.
        await expect(page.getByText(SAVED)).toHaveCount(0)
        expect(await status(app, id)).not.toBe('ended')
      } else {
        await expect(page.getByText(SAVED)).toBeVisible()
        await expect.poll(() => status(app, id), { timeout: 15_000 }).toBe('ended')
      }
    } finally {
      await page.unrouteAll({ behavior: 'ignoreErrors' })
      await page.close()
      await stopAgent(app.stand.daemonURL, id)
    }
  })
}
