/**
 * The queue under a terminal (.ai/04-ui.md § Queued messages; a user's
 * report, translated: "While waiting for my limits to reset, I queue up some
 * messages, but on the iPhone app I can't edit or remove them from the
 * queue"). Messages held by the daemon (ADR-053) show under the phone's
 * Terminal tab and in the app's terminal pane, with the chat's Edit, Cancel
 * and Send now, never over the terminal's rows, and only while any wait.
 *
 * Against the sandboxed stand: the fake claude sends no hooks, so the spec
 * posts them as the shim would, and queues through the daemon's own route.
 * Nothing here types into a session it did not start (rule 7).
 *
 * With TERMINAL_QUEUE_SHOTS set to a folder, the dark states are saved there.
 */
import { mkdirSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { devices, type Locator, type Page } from '@playwright/test'
import { expect, stopAgent, test } from './fixtures'
import type { StandState } from './stand'

const shots = process.env.TERMINAL_QUEUE_SHOTS
const QUEUED = 'Queued — goes in after the current turn'

async function startSession(stand: StandState, name: string) {
  const cwd = stand.sessions[0]!.cwd
  const post = (p: string, body: unknown, headers: Record<string, string> = {}) => fetch(`${stand.daemonURL}${p}`, {
    method: 'POST', headers: { 'Content-Type': 'application/json', ...headers }, body: JSON.stringify(body),
  })
  const r = await post('/v1/agents', { cwd })
  expect(r.ok).toBe(true)
  const { session_id: id } = await r.json() as { session_id: string }
  await fetch(`${stand.daemonURL}/v1/sessions/${id}/name`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }) })
  const row = await (await fetch(`${stand.daemonURL}/v1/sessions/${id}`)).json() as { session?: { pid?: number }; pid?: number }
  const pid = row.session?.pid ?? row.pid ?? 0
  expect(pid).toBeGreaterThan(1)
  const { token } = JSON.parse(readFileSync(path.join(stand.dir, 'data', 'runtime.json'), 'utf8')) as { token: string }
  const hook = async (body: Record<string, unknown>) => {
    const res = await post('/v1/hook', { cwd, transcript_path: '', session_id: id, ...body }, { Authorization: `Bearer ${token}`, 'X-Caprock-Ppid': String(pid) })
    expect(res.status, `hook ${String(body.hook_event_name)}`).toBeLessThan(300)
  }
  // Mid-turn, as the daemon reads it from the hooks, then two held messages.
  await hook({ hook_event_name: 'SessionStart', source: 'startup' })
  await hook({ hook_event_name: 'UserPromptSubmit', prompt: 'Refactor the parser', prompt_id: 'p1' })
  await expect.poll(async () => ((await (await fetch(`${stand.daemonURL}/v1/agents/${id}/queue`)).json()) as { waiting: string }).waiting, { timeout: 20_000 }).toBe('turn')
  for (const text of ['then run the tests and commit', 'and open a pull request']) {
    const q = await post(`/v1/agents/${id}/queue`, { text })
    expect(((await q.json()) as { sent?: boolean }).sent).toBe(false)
  }
  return { id }
}

const queued = async (stand: StandState, id: string) => ((await (await fetch(`${stand.daemonURL}/v1/agents/${id}/queue`)).json()) as { messages?: { text: string }[] }).messages?.map((m) => m.text) ?? []

async function shot(page: Page, file: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.screenshot({ path: path.join(shots, file) })
}

/** The strip starts at or below the terminal's last row: it covers none of it. */
async function below(strip: Locator, host: Locator) {
  const s = (await strip.boundingBox())!
  const h = (await host.boundingBox())!
  expect(s.y).toBeGreaterThanOrEqual(h.y + h.height - 1)
}

/** Edit one, cancel the other: the daemon's queue follows, and the strip goes. */
async function editAndCancel(strip: Locator, stand: StandState, id: string) {
  await strip.getByRole('button', { name: 'Edit the queued message: and open a pull request' }).click()
  const box = strip.getByRole('textbox', { name: 'Edit the queued message' })
  await box.fill('and open a draft pull request')
  await strip.getByRole('button', { name: 'Save' }).click()
  await expect(strip).toContainText('and open a draft pull request')
  await expect.poll(() => queued(stand, id)).toEqual(['then run the tests and commit', 'and open a draft pull request'])
  await strip.getByRole('button', { name: 'Cancel the queued message: then run the tests and commit' }).click()
  await expect.poll(() => queued(stand, id)).toEqual(['and open a draft pull request'])
  await strip.getByRole('button', { name: 'Cancel the queued message: and open a draft pull request' }).click()
  await expect(strip).toHaveCount(0)
  expect(await queued(stand, id)).toEqual([])
}

test('the phone\'s Terminal tab shows the queue under the terminal, with Edit and Cancel (390×844)', async ({ browser, stand }) => {
  test.setTimeout(90_000)
  const size = { width: 390, height: 844 }
  const { id } = await startSession(stand, 'e2e terminal queue phone')
  const ctx = await browser.newContext({ ...devices['Pixel 7'], viewport: size, screen: size, colorScheme: 'dark' })
  try {
    const page = await ctx.newPage()
    await page.addInitScript(() => { localStorage.setItem('caprock.phone.installHint', '1'); localStorage.setItem('caprock.theme', 'dark') })
    await page.goto(`${stand.pageURL}/#/session/${encodeURIComponent(id)}?tab=terminal`)
    const strip = page.locator('[data-terminal-queue]')
    await expect(strip).toContainText('then run the tests and commit', { timeout: 20_000 })
    await expect(strip).toContainText('and open a pull request')
    await expect(strip).toContainText(`${QUEUED} · 1 of 2`)
    await expect(strip.getByRole('button', { name: 'Send now' })).toHaveCount(2)
    const host = page.locator(`[data-term-host][data-term-session="${id}"]`)
    await below(strip, host)
    // Every button inside the phone's width, and no sideways scroll.
    for (const b of await strip.getByRole('button').all()) {
      const r = (await b.boundingBox())!
      expect(r.x).toBeGreaterThanOrEqual(0)
      expect(r.x + r.width).toBeLessThanOrEqual(size.width)
    }
    expect(await page.evaluate(() => document.scrollingElement!.scrollWidth)).toBeLessThanOrEqual(size.width)
    await strip.scrollIntoViewIfNeeded()
    await shot(page, 'terminal-queue-phone-390.png')
    await editAndCancel(strip, stand, id)
  } finally {
    await ctx.close()
    await stopAgent(stand.daemonURL, id)
  }
})

test('the app\'s terminal pane shows the queue between the terminal and the bottom edge (1440×900)', async ({ app, page, stand }) => {
  test.setTimeout(90_000)
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.addInitScript(() => { localStorage.setItem('caprock.theme', 'dark') })
  const name = 'e2e terminal queue desk'
  const { id } = await startSession(stand, name)
  try {
    await app.open()
    await app.row(name).first().click()
    await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${name}`), selected: true })).toBeVisible()
    await app.waitTerm(id, 'fake-claude ready')
    const strip = page.locator('[data-terminal-queue]')
    await expect(strip).toContainText('then run the tests and commit', { timeout: 20_000 })
    await expect(strip).toContainText(`${QUEUED} · 2 of 2`)
    const host = page.locator(`[data-term-host][data-term-session="${id}"]`)
    await below(strip, host)
    await shot(page, 'terminal-queue-desk-1440.png')
    await editAndCancel(strip, stand, id)
  } finally {
    await page.close()
    await stopAgent(stand.daemonURL, id)
  }
})
