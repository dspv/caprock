/**
 * The phone's chat follows a long reply (.ai/21-app.md § The scrolling rule):
 * a reader at the bottom of a phone chat at 390 px sees a long Markdown reply
 * arrive and the view stays at the bottom, under it; the keyboard rising
 * (the chat getting shorter) and the reply growing by layout after it is
 * drawn keep it there too. A reader who scrolled up stays where they are and
 * gets the pill.
 */
import { appendFileSync, mkdirSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { devices, type Page } from '@playwright/test'
import { expect, stopAgent, test } from './fixtures'
import type { StandState } from './stand'

const LONG = [
  '## What changed',
  '',
  ...Array.from({ length: 24 }, (_, i) => `${i + 1}. **Step ${i + 1}**: a sentence long enough to wrap on a phone at 390 px, twice over.`),
  '',
  '```go',
  ...Array.from({ length: 20 }, (_, i) => `func step${i}(ctx context.Context) error { return nil } // line ${i}`),
  '```',
  '',
  'The end of the long reply.',
].join('\n')

function lines(sessionId: string, cwd: string, from: number, turns: { user: string; reply: string }[]): string {
  const t0 = Date.now() - 600_000
  let n = from
  const base = (type: string, extra: Record<string, unknown>) => {
    n++
    return JSON.stringify({
      isSidechain: false, userType: 'external', entrypoint: 'cli', cwd, sessionId, version: '2.1.296', gitBranch: 'master',
      parentUuid: n > 1 ? `u-${n - 1}` : null, type, uuid: `u-${n}`, timestamp: new Date(t0 + n * 1000).toISOString(), ...extra,
    })
  }
  const usage = { input_tokens: 10, output_tokens: 20, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, service_tier: 'standard' }
  return turns.map((t) => [
    base('user', { promptId: `p-${n}`, message: { role: 'user', content: [{ type: 'text', text: t.user }] } }),
    base('assistant', { requestId: `req-${n}`, message: { model: 'claude-sonnet-4-6', id: `msg-${n}`, type: 'message', role: 'assistant', content: [{ type: 'text', text: t.reply }], usage } }),
  ].join('\n')).join('\n') + '\n'
}

function transcriptPath(stand: StandState, id: string, cwd: string): string {
  const dir = path.join(stand.dir, 'home', '.claude', 'projects', cwd.replace(/[^A-Za-z0-9]/g, '-'))
  mkdirSync(dir, { recursive: true })
  return path.join(dir, `${id}.jsonl`)
}

/** How far the conversation is from its bottom, in px. */
const fromBottom = (page: Page) => page.getByRole('log').evaluate((el) => Math.round(el.scrollHeight - el.scrollTop - el.clientHeight))

test('the phone chat follows a long reply, a shorter chat and a reply that grows by layout; scrolled up, it stays', async ({ browser, stand }) => {
  test.setTimeout(90_000)
  const r = await fetch(`${stand.daemonURL}/v1/agents`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ chat: true }) })
  const chat = await r.json() as { session_id: string }
  expect(r.ok, JSON.stringify(chat)).toBe(true)
  const ctx = await browser.newContext({ ...devices['Pixel 7'], viewport: { width: 390, height: 844 }, screen: { width: 390, height: 844 } })
  try {
    const { cwd } = await (await fetch(`${stand.daemonURL}/v1/sessions/${chat.session_id}`)).json() as { cwd: string }
    const file = transcriptPath(stand, chat.session_id, cwd)
    await new Promise((res) => setTimeout(res, 1000))
    const early = Array.from({ length: 8 }, (_, i) => ({ user: `question ${i}`, reply: `Answer ${i}: a few words that take a line or two on a phone.` }))
    writeFileSync(file, lines(chat.session_id, cwd, 0, early))
    let n = early.length * 2

    const page = await ctx.newPage()
    await page.addInitScript(() => { localStorage.setItem('caprock.phone.installHint', '1') })
    await page.goto(`${stand.pageURL}/#/chats/${chat.session_id}`)
    const log = page.getByRole('log')
    await expect(log.getByText('Answer 7:')).toBeVisible({ timeout: 20_000 })
    await expect.poll(() => fromBottom(page)).toBeLessThanOrEqual(4)

    // The keyboard rises: the chat gets shorter at once (Safari), and the
    // bottom stays in view.
    await page.setViewportSize({ width: 390, height: 520 })
    await expect.poll(() => fromBottom(page)).toBeLessThanOrEqual(4)
    await page.setViewportSize({ width: 390, height: 844 })
    await expect.poll(() => fromBottom(page)).toBeLessThanOrEqual(4)

    // The keyboard rises in the iOS app: the chat's height eases down with
    // it (lib/phone useFillViewport's `follow`), a few px a frame. Each step
    // is followed, and the chat still follows what comes after.
    await page.locator('[data-chat-view]').evaluate((el) => {
      let box = el.parentElement
      while (box && !box.style.height) box = box.parentElement
      box!.style.transition = 'height 250ms cubic-bezier(0.2, 0.8, 0.2, 1)'
    })
    await page.setViewportSize({ width: 390, height: 520 })
    // Polled, not a fixed wait: on a loaded runner the 250 ms ease can end late (rule 13).
    await expect.poll(() => fromBottom(page)).toBeLessThanOrEqual(4)

    // A long reply lands with the keyboard up: the view follows it to its last line.
    appendFileSync(file, lines(chat.session_id, cwd, n, [{ user: 'what changed?', reply: LONG }]))
    n += 2
    await expect(log.getByText('The end of the long reply.')).toBeVisible({ timeout: 20_000 })
    await expect.poll(() => fromBottom(page)).toBeLessThanOrEqual(4)
    await expect(page.getByRole('button', { name: /\d+ new/ })).toHaveCount(0)
    await page.setViewportSize({ width: 390, height: 844 })
    // Polled, not a fixed wait: on a loaded runner the 250 ms ease can end late (rule 13).
    await expect.poll(() => fromBottom(page)).toBeLessThanOrEqual(4)

    // The last reply grows by layout alone (a picture loading, a font, a
    // code block re-measured): no node changes, and the view follows in the
    // same frames, not at whatever changes next. The poll above often passes
    // while the box is still easing taller, so this growth can land between
    // the browser pulling scrollTop up and that scroll event: still followed
    // (lib/useStickToBottom movedAway, 2026-12-12).
    const after = await page.locator('[data-phone-reply]').last().evaluate((el) => new Promise<number>((done) => {
      (el as HTMLElement).style.paddingBottom = '400px'
      const log = el.closest('[role=log]')!
      requestAnimationFrame(() => requestAnimationFrame(() => done(Math.round(log.scrollHeight - log.scrollTop - log.clientHeight))))
    }))
    expect(after).toBeLessThanOrEqual(4)

    // Scrolled up, a reply moves nothing and the pill counts it.
    await log.evaluate((el) => { el.scrollTop = el.scrollTop - 600; el.dispatchEvent(new Event('scroll')) })
    await page.waitForTimeout(100)
    const top = await log.evaluate((el) => el.scrollTop)
    appendFileSync(file, lines(chat.session_id, cwd, n, [{ user: 'and then?', reply: 'Another reply, read later.' }]))
    await expect(page.getByRole('button', { name: /\d+ new/ })).toBeVisible({ timeout: 20_000 })
    expect(Math.abs(await log.evaluate((el) => el.scrollTop) - top)).toBeLessThanOrEqual(1)
  } finally {
    await ctx.close()
    await stopAgent(stand.daemonURL, chat.session_id)
  }
})
