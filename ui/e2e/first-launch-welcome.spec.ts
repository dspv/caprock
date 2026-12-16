/**
 * A new install's first launch is one welcome screen, and nothing else
 * piled on it (owner, 2026-12-16, translated: "on first launch it asks far
 * too many questions at once").
 *
 * - In the app, the welcome is the app's own first page (app/fallback): the
 *   shell hands its answers to the dashboard (`app_welcome`), which applies
 *   them and asks nothing more — no sheet, no update card, no keys line, no
 *   plan question.
 * - In a browser tab the welcome is the dashboard's sheet, alone.
 * - In an app that found a daemon already running, the sheet carries the
 *   update switch, and the separate update card stays away.
 *
 * The stand is an install past its first run, so each test owns its state
 * on the page: the daemon's answers reach the page as a new install's
 * (none), and every write of settings is answered at the page — the shared
 * stand's daemon never gets a welcome mark, and never turns its release
 * check on (that would ask GitHub). The shell is a stub in the page.
 */
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

type Handover = { updates: boolean; link: boolean } | null

/** A fresh install as the page sees it; returns the settings writes the page made. */
async function freshInstall(page: Page): Promise<Record<string, unknown>[]> {
  const writes: Record<string, unknown>[] = []
  await page.route(/\/v1\/settings$/, async (route) => {
    const req = route.request()
    if (req.method() !== 'GET') {
      writes.push(req.postDataJSON() as Record<string, unknown>)
      await route.fulfill({ json: {} })
      return
    }
    const res = await route.fetch()
    const body = await res.json() as Record<string, unknown>
    await route.fulfill({ response: res, json: { ...body, prompts: {}, update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0 } })
  })
  return writes
}

/** The desktop shell, stubbed: what its welcome handed over, and the updater. */
async function stubShell(page: Page, handed: Handover, asked: boolean) {
  await page.addInitScript(([h, a]) => {
    const w = window as unknown as { __TAURI_INTERNALS__: unknown; __shell: { calls: string[]; handed: unknown; asked: boolean } }
    w.__shell = { calls: [], handed: h, asked: a }
    const s = w.__shell
    w.__TAURI_INTERNALS__ = {
      invoke: async (cmd: string) => {
        s.calls.push(cmd)
        if (cmd === 'app_welcome') { const x = s.handed; s.handed = null; return x }
        if (cmd === 'app_update_status') return { version: '0.235.0', supported: true, asked: s.asked, phase: 'idle' }
        if (cmd === 'app_update_asked') { s.asked = true; return null }
        return null
      },
      transformCallback: () => 0,
    }
  }, [handed, asked] as const)
}

const shellCalls = (page: Page) => page.evaluate(() => (window as unknown as { __shell: { calls: string[] } }).__shell.calls)

/** Nothing else asks on the first open: no update card, keys line or plan question. */
async function nothingPiledOn(page: Page) {
  await expect(page.getByRole('dialog', { name: 'Check for updates automatically?' })).toHaveCount(0)
  await expect(page.getByRole('status', { name: 'Keys to move around' })).toHaveCount(0)
  await expect(page.locator('[data-plan-ask], [data-set-plan]')).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Take Caprock with you' })).toHaveCount(0)
}

test('in the app, the first page’s answers are applied and nothing more is asked', async ({ app, page }, info) => {
  const writes = await freshInstall(page)
  // The shell marked the update question answered when the page's answer was pressed.
  await stubShell(page, { updates: true, link: false }, true)
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  await expect.poll(() => writes.some((w) => w.update_checks === true)).toBe(true)
  await expect.poll(() => writes.some((w) => typeof (w.prompts as Record<string, number> | undefined)?.['welcome-done'] === 'number')).toBe(true)
  expect(await shellCalls(page)).toContain('app_welcome')
  await expect(page.getByRole('dialog', { name: 'Welcome to Caprock' })).toHaveCount(0)
  await nothingPiledOn(page)
  await page.screenshot({ path: info.outputPath('first-launch-app-after-welcome.png') })
})

test('in a browser tab, the welcome is one sheet with nothing on top of it', async ({ app, page }, info) => {
  await freshInstall(page)
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  const dialog = page.getByRole('dialog', { name: 'Welcome to Caprock' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('Is this your first Caprock?')
  // Update checks are the app's question; a browser tab has none to ask.
  await expect(dialog.getByRole('switch', { name: 'Check for updates' })).toHaveCount(0)
  // The one-offer slot: no strip under the sheet.
  await expect(page.getByRole('region', { name: 'Question from Caprock' })).toHaveCount(0)
  await nothingPiledOn(page)
  await page.screenshot({ path: info.outputPath('first-launch-browser.png') })
  await dialog.getByRole('button', { name: /This is my first Caprock/ }).click()
  await expect(dialog).toBeHidden()
  await nothingPiledOn(page)
})

test('in an app that found Caprock running, the sheet carries the update switch and the card stays away', async ({ app, page }, info) => {
  const writes = await freshInstall(page)
  await stubShell(page, null, false)
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  const dialog = page.getByRole('dialog', { name: 'Welcome to Caprock' })
  await expect(dialog).toBeVisible()
  const sw = dialog.getByRole('switch', { name: 'Check for updates' })
  await expect(sw).toHaveAttribute('aria-checked', 'true')
  await expect(dialog).toContainText('Nothing about you or your work is sent')
  await nothingPiledOn(page)
  await dialog.screenshot({ path: info.outputPath('first-launch-sheet-with-updates.png') })
  await sw.click()
  await expect(sw).toHaveAttribute('aria-checked', 'false')
  await dialog.getByRole('button', { name: /This is my first Caprock/ }).click()
  await expect(dialog).toBeHidden()
  await expect.poll(() => shellCalls(page)).toContain('app_update_asked')
  expect(writes.some((w) => 'update_checks' in w)).toBe(false)
  await nothingPiledOn(page)
})
