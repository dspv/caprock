/**
 * The phone's chat while the agent works (.ai/04-ui.md § Chat, *What you
 * send*; owner, 2026-12-01, translated: "when a session is working and I
 * send a message from the phone, very often it doesn't show in the chat …
 * I'd like to SEE that the message went — that it's queued"), and its field
 * under a long dictation ("the text field has no scroll, so I can't see
 * what's being written").
 *
 * Against the sandboxed stand, in a phone profile (isMobile, hasTouch) at
 * 390×844 and 360×740. The fake claude sends no hooks, so the spec posts
 * them as the shim would; nothing here types into a session it did not
 * start (rule 7). Dictation is the page's own Web Speech path with the
 * recogniser stubbed: no microphone, no OS dialog.
 *
 * With PHONE_QUEUE_SHOTS set to a folder, the states are saved there.
 */
import { appendFileSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { devices, type Browser, type Page } from '@playwright/test'
import { expect, stopAgent, test } from './fixtures'
import type { StandState } from './stand'

const shots = process.env.PHONE_QUEUE_SHOTS
const SIZES = [{ width: 390, height: 844 }, { width: 360, height: 740 }] as const
const QUEUED = 'Queued — goes in after the current turn'

async function phone(browser: Browser, size: { width: number; height: number }, scheme: 'light' | 'dark' = 'light') {
  const ctx = await browser.newContext({ ...devices['Pixel 7'], viewport: size, screen: size, colorScheme: scheme })
  return ctx
}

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
  return { id, hook }
}

async function shot(page: Page, file: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.screenshot({ path: path.join(shots, file) })
}

for (const size of SIZES) {
  test(`a message sent while the agent works shows at once as Queued, survives a reload, and lands once (${size.width}×${size.height})`, async ({ browser, stand }) => {
    test.setTimeout(90_000)
    const { id, hook } = await startSession(stand, `e2e phone queue ${size.width}`)
    const ctx = await phone(browser, size)
    try {
      // The agent is mid-turn.
      await hook({ hook_event_name: 'SessionStart', source: 'startup' })
      await hook({ hook_event_name: 'UserPromptSubmit', prompt: 'Refactor the parser', prompt_id: 'p1' })
      const page = await ctx.newPage()
      await page.addInitScript(() => { localStorage.setItem('caprock.phone.installHint', '1') })
      await page.goto(`${stand.pageURL}/#/session/${encodeURIComponent(id)}?tab=chat`)
      const log = page.getByRole('log')
      await expect(log.getByText('Refactor the parser')).toBeVisible({ timeout: 20_000 })

      const field = page.getByRole('textbox', { name: 'Type to the session' })
      await field.click()
      await field.fill('then run the tests and commit')
      await page.getByRole('button', { name: 'Send', exact: true }).click()
      // At once: the daemon holds it, and the chat says so.
      const held = log.locator('[data-queued-id]')
      await expect(held).toContainText('then run the tests and commit', { timeout: 3000 })
      await expect(held).toContainText(QUEUED)
      await shot(page, `queued-${size.width}.png`)

      // The turn ends: the daemon types it in, and until the session records
      // it the bubble stays — read back from the daemon after a reload.
      await hook({ hook_event_name: 'Stop' })
      await expect(held).toHaveCount(0)
      const out = log.locator('[data-outgoing]')
      await expect(out).toContainText('then run the tests and commit')
      await page.reload()
      await expect(log.getByText('Refactor the parser')).toBeVisible({ timeout: 20_000 })
      await expect(out).toContainText('then run the tests and commit')
      // Not recorded for a while: Claude Code holds it.
      await expect(log.locator('[data-outgoing="queued"]')).toContainText(QUEUED, { timeout: 12_000 })

      // Claude Code records it: one bubble, the session's own.
      await hook({ hook_event_name: 'UserPromptSubmit', prompt: 'then run the tests and commit', prompt_id: 'p2' })
      await expect(out).toHaveCount(0)
      await expect(log.getByText('then run the tests and commit')).toHaveCount(1)
      await shot(page, `landed-${size.width}.png`)

      // A send that does not reach the daemon: its bubble says Not sent, with Retry.
      await page.route('**/v1/agents/*/queue', (route) => (route.request().method() === 'POST' ? route.fulfill({ status: 502, body: 'bad gateway' }) : route.fallback()))
      await field.click()
      await field.fill('and open a pull request')
      await page.getByRole('button', { name: 'Send', exact: true }).click()
      const failed = log.locator('[data-outgoing="failed"]')
      await expect(failed).toContainText('and open a pull request')
      await expect(failed).toContainText('Not sent')
      await shot(page, `failed-${size.width}.png`)
      await page.unroute('**/v1/agents/*/queue')
      await failed.getByRole('button', { name: 'Retry' }).click()
      await expect(failed).toHaveCount(0)
      await expect(held).toContainText('and open a pull request')
      expect(await page.evaluate(() => document.scrollingElement!.scrollWidth)).toBeLessThanOrEqual(size.width)
    } finally {
      await ctx.close()
      await stopAgent(stand.daemonURL, id)
    }
  })

  test(`a long dictation grows the field to its cap and keeps the newest words in view (${size.width}×${size.height})`, async ({ browser, stand }) => {
    test.setTimeout(60_000)
    const { id } = await startSession(stand, `e2e phone dictation ${size.width}`)
    const ctx = await phone(browser, size)
    try {
      const page = await ctx.newPage()
      await page.addInitScript(() => {
        localStorage.setItem('caprock.phone.installHint', '1')
        try { localStorage.setItem('caprock.speech.lang', 'en-US') } catch { /* no storage */ }
        // The recogniser, stubbed: the spec hands it what it "heard".
        type Handler = ((e: unknown) => void) | null
        class FakeRecognition {
          lang = ''
          continuous = false
          interimResults = false
          onresult: Handler = null
          onerror: Handler = null
          onend: (() => void) | null = null
          start() { (window as unknown as { __rec: FakeRecognition }).__rec = this }
          stop() { setTimeout(() => this.onend?.(), 10) }
          abort() { this.stop() }
        }
        const w = window as unknown as { SpeechRecognition: unknown; webkitSpeechRecognition: unknown }
        w.SpeechRecognition = FakeRecognition
        w.webkitSpeechRecognition = FakeRecognition
      })
      await page.goto(`${stand.pageURL}/#/session/${encodeURIComponent(id)}?tab=chat`)
      const field = page.getByRole('textbox', { name: 'Type to the session' })
      await expect(field).toBeVisible({ timeout: 20_000 })
      await page.getByRole('button', { name: 'Dictate' }).click()
      await page.waitForFunction(() => !!(window as unknown as { __rec?: unknown }).__rec, undefined, { polling: 100, timeout: 5000 })

      const words = 'please look at the failing build on the release branch then fix the flaky test in the queue package and tell me what you changed'.split(' ')
      let heard = ''
      const fit = () => field.evaluate((el: HTMLTextAreaElement) => ({
        h: el.clientHeight, sh: el.scrollHeight, top: el.scrollTop,
        cap: Math.round((window.visualViewport?.height ?? window.innerHeight) * 0.4),
        overflow: getComputedStyle(el).overflowY,
        bottom: el.getBoundingClientRect().bottom, vh: window.innerHeight,
      }))
      for (let round = 0; round < 4; round++) {
        for (const w of words) {
          heard = heard ? `${heard} ${w}` : w
          await page.evaluate((t) => {
            const rec = (window as unknown as { __rec: { onresult: (e: unknown) => void } }).__rec
            rec.onresult({ results: [{ isFinal: false, 0: { transcript: t } }] })
          }, heard)
        }
        // After each burst of words the newest are in view.
        const f = await fit()
        expect(f.top + f.h, `round ${round}: the last line is shown`).toBeGreaterThanOrEqual(f.sh - 2)
      }
      await expect(field).toHaveValue(heard)
      const f = await fit()
      // Grown to its cap (40% of what is visible), then scrolling inside.
      expect(f.sh).toBeGreaterThan(f.h)
      expect(f.h).toBeGreaterThan(132)
      expect(f.h).toBeLessThanOrEqual(f.cap + 2)
      expect(f.overflow).toBe('auto')
      expect(f.bottom).toBeLessThanOrEqual(f.vh)
      // A finger can scroll back up through it, and the next words bring it back down.
      await field.evaluate((el: HTMLTextAreaElement) => { el.scrollTop = 0 })
      expect(await field.evaluate((el: HTMLTextAreaElement) => el.scrollTop)).toBe(0)
      await shot(page, `dictation-top-${size.width}.png`)
      heard = `${heard} and that is all`
      await page.evaluate((t) => {
        const rec = (window as unknown as { __rec: { onresult: (e: unknown) => void } }).__rec
        rec.onresult({ results: [{ isFinal: false, 0: { transcript: t } }] })
      }, heard)
      const g = await fit()
      expect(g.top + g.h).toBeGreaterThanOrEqual(g.sh - 2)
      await shot(page, `dictation-${size.width}.png`)
      expect(await page.evaluate(() => document.scrollingElement!.scrollWidth)).toBeLessThanOrEqual(size.width)
    } finally {
      await ctx.close()
      await stopAgent(stand.daemonURL, id)
    }
  })
}

// The two gaps #1191 left (2026-12-01): a message Claude Code takes into the
// running turn is recorded only as a queued_command attachment in the
// transcript — no user line, maybe no hook — and the bubble used to vanish 15 s
// after the Stop with nothing in its place; one no record ever carries now
// ends as a clear state, read back from the daemon's database after a reload.
test('taken in mid-turn, the transcript\'s record replaces the bubble; one never recorded ends as Sent — not shown in the transcript (390×844)', async ({ browser, stand }) => {
  test.setTimeout(120_000)
  const size = SIZES[0]
  const { id, hook } = await startSession(stand, 'e2e phone mid-turn')
  const cwd = stand.sessions[0]!.cwd
  const dir = path.join(stand.dir, 'home', '.claude', 'projects', cwd.replace(/[^A-Za-z0-9]/g, '-'))
  const transcript = path.join(dir, `${id}.jsonl`)
  mkdirSync(dir, { recursive: true })
  writeFileSync(transcript, '')
  const line = { isSidechain: false, userType: 'external', entrypoint: 'cli', cwd, sessionId: id, version: '2.1.333' }
  const write = (o: Record<string, unknown>) => appendFileSync(transcript, `${JSON.stringify({ ...line, timestamp: new Date().toISOString(), ...o })}\n`)
  const ctx = await phone(browser, size)
  try {
    await hook({ hook_event_name: 'SessionStart', source: 'startup', transcript_path: transcript })
    // The hook first, then the transcript's line, as Claude Code writes them:
    // both are keyed prompt:p1, and the first stored is the one kept.
    await hook({ hook_event_name: 'UserPromptSubmit', prompt: 'Refactor the parser', prompt_id: 'p1', transcript_path: transcript })
    write({ type: 'user', uuid: 'u-1', parentUuid: null, promptId: 'p1', message: { role: 'user', content: 'Refactor the parser' } })
    const page = await ctx.newPage()
    await page.addInitScript(() => { localStorage.setItem('caprock.phone.installHint', '1') })
    await page.goto(`${stand.pageURL}/#/session/${encodeURIComponent(id)}?tab=chat`)
    const log = page.getByRole('log')
    await expect(log.getByText('Refactor the parser')).toBeVisible({ timeout: 20_000 })
    const field = page.getByRole('textbox', { name: 'Type to the session' })
    const out = log.locator('[data-outgoing]')
    // The daemon reads the turn from the hooks it has stored: wait until it
    // reads what the spec posted before a send depends on it.
    const waitingIs = (w: string) => expect.poll(async () => ((await (await fetch(`${stand.daemonURL}/v1/agents/${id}/queue`)).json()) as { waiting: string }).waiting, { timeout: 20_000 }).toBe(w)

    // Held by the daemon, then typed in at the Stop: Claude Code is in a
    // turn the hooks did not show, and takes it into that turn.
    await waitingIs('turn')
    await field.click()
    await field.fill('also check the logs')
    await page.getByRole('button', { name: 'Send', exact: true }).click()
    await expect(log.locator('[data-queued-id]')).toContainText('also check the logs', { timeout: 5000 })
    await hook({ hook_event_name: 'Stop', transcript_path: transcript })
    await expect(out).toContainText('also check the logs')
    write({ type: 'queue-operation', operation: 'enqueue', content: 'also check the logs' })
    write({ type: 'queue-operation', operation: 'dequeue' })
    write({ type: 'attachment', uuid: 'at-1', parentUuid: 'u-1', attachment: { type: 'queued_command', prompt: 'also check the logs', source_uuid: 'q-1', commandMode: 'prompt', origin: { kind: 'human' } } })
    // The record is the message now, once; the bubble gave way to it.
    await expect(out).toHaveCount(0, { timeout: 30_000 })
    await expect(log.getByText('also check the logs')).toHaveCount(1)
    await hook({ hook_event_name: 'Stop', transcript_path: transcript })

    // Typed in at the prompt, and its turn ends with no record of it at all.
    await waitingIs('')
    await field.click()
    await field.fill('and bump the version')
    await page.getByRole('button', { name: 'Send', exact: true }).click()
    await expect(out).toContainText('and bump the version')
    await hook({ hook_event_name: 'Stop', transcript_path: transcript })
    const lost = log.locator('[data-outgoing="unrecorded"]')
    await expect(lost).toContainText('Sent — not shown in the transcript', { timeout: 30_000 })
    await shot(page, `unrecorded-${size.width}.png`)
    // Kept by the daemon: a reload draws it again, the same way.
    await page.reload()
    await expect(log.getByText('Refactor the parser')).toBeVisible({ timeout: 20_000 })
    await expect(lost).toContainText('and bump the version')
    await expect(lost).toContainText('Sent — not shown in the transcript')
    // Dismiss puts it away, for a reload too.
    await lost.getByRole('button', { name: 'Dismiss' }).click()
    await expect(out).toHaveCount(0)
    await page.reload()
    await expect(log.getByText('Refactor the parser')).toBeVisible({ timeout: 20_000 })
    await expect(out).toHaveCount(0)
    expect(await page.evaluate(() => document.scrollingElement!.scrollWidth)).toBeLessThanOrEqual(size.width)
  } finally {
    await ctx.close()
    await stopAgent(stand.daemonURL, id)
  }
})

test('the queued and failed bubbles in the dark (390×844)', async ({ browser, stand }) => {
  test.skip(!shots, 'pictures only: PHONE_QUEUE_SHOTS')
  test.setTimeout(60_000)
  const { id, hook } = await startSession(stand, 'e2e phone queue dark')
  const ctx = await phone(browser, SIZES[0], 'dark')
  try {
    await hook({ hook_event_name: 'SessionStart', source: 'startup' })
    await hook({ hook_event_name: 'UserPromptSubmit', prompt: 'Refactor the parser', prompt_id: 'p1' })
    const page = await ctx.newPage()
    await page.addInitScript(() => { localStorage.setItem('caprock.phone.installHint', '1'); localStorage.setItem('caprock.theme', 'dark') })
    await page.goto(`${stand.pageURL}/#/session/${encodeURIComponent(id)}?tab=chat`)
    const log = page.getByRole('log')
    await expect(log.getByText('Refactor the parser')).toBeVisible({ timeout: 20_000 })
    const field = page.getByRole('textbox', { name: 'Type to the session' })
    await field.click()
    await field.fill('then run the tests and commit')
    await page.getByRole('button', { name: 'Send', exact: true }).click()
    await expect(log.locator('[data-queued-id]')).toContainText(QUEUED)
    await page.route('**/v1/agents/*/queue', (route) => (route.request().method() === 'POST' ? route.fulfill({ status: 502, body: 'bad gateway' }) : route.fallback()))
    await field.click()
    await field.fill('and open a pull request')
    await page.getByRole('button', { name: 'Send', exact: true }).click()
    await expect(log.locator('[data-outgoing="failed"]')).toBeVisible()
    await shot(page, 'dark-queued-failed-390.png')
  } finally {
    await ctx.close()
    await stopAgent(stand.daemonURL, id)
  }
})
