/**
 * A phone's chat ends where the screen does (.ai/04-ui.md § From a phone,
 * *The chat fills the screen*; owner, 2026-12-25, on the iPhone app: scrolled
 * to the end, the composer sat a sixth of the screen up with empty page under
 * it). Scrolled to the very end, the page is no taller than the screen and the
 * field is on its bottom edge — also with a bar drawn above the dashboard, as
 * the remote page draws its computer switcher and install strip, and after it
 * goes. The session's chat is a card that keeps the shell's 12 px margin
 * under it, as at its sides. A phone profile at 390×844 (headless Chromium
 * reports no safe area, so the edge is the screen's).
 */
import { mkdirSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { devices, type Page } from '@playwright/test'
import { expect, stopAgent, test } from './fixtures'
import type { StandState } from './stand'

/** Enough conversation to scroll: eight questions, eight long answers. */
function transcript(sessionId: string, cwd: string): string {
  let n = 0
  const t0 = Date.now() - 600_000
  const base = (type: string, extra: Record<string, unknown>) => {
    n++
    return JSON.stringify({
      isSidechain: false, userType: 'external', entrypoint: 'cli', cwd, sessionId, version: '2.1.296', gitBranch: 'master',
      parentUuid: n > 1 ? `u-${n - 1}` : null, type, uuid: `u-${n}`, timestamp: new Date(t0 + n * 1000).toISOString(), ...extra,
    })
  }
  const usage = { input_tokens: 10, output_tokens: 20, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, service_tier: 'standard' }
  const out: string[] = []
  for (let i = 0; i < 8; i++) {
    out.push(base('user', { promptId: `p-${i}`, message: { role: 'user', content: [{ type: 'text', text: `Question ${i}: the battery was charged recently and all was fine. What happened?` }] } }))
    out.push(base('assistant', { requestId: `req-${i}`, message: { model: 'claude-sonnet-4-6', id: `msg-${i}`, type: 'message', role: 'assistant', content: [{ type: 'text', text: `Answer ${i}. ${'The alternator, a parasitic drain and the cold, each in turn. '.repeat(6)}` }], usage } }))
  }
  return out.join('\n') + '\n'
}

async function seed(stand: StandState, id: string, cwd: string): Promise<void> {
  const dir = path.join(stand.dir, 'home', '.claude', 'projects', cwd.replace(/[^A-Za-z0-9]/g, '-'))
  mkdirSync(dir, { recursive: true })
  await new Promise((r) => setTimeout(r, 1000))
  writeFileSync(path.join(dir, `${id}.jsonl`), transcript(id, cwd))
}

/** Scrolls the page and every scroller in it to the very end, then reads the edges. */
function atTheEnd(page: Page): Promise<{ doc: number; screen: number; field: number; card: number }> {
  return page.evaluate(() => {
    window.scrollTo(0, document.scrollingElement!.scrollHeight)
    for (const el of document.querySelectorAll<HTMLElement>('*')) {
      if (el.scrollHeight > el.clientHeight + 4 && /auto|scroll/.test(getComputedStyle(el).overflowY)) el.scrollTop = el.scrollHeight
    }
    const field = document.querySelector('[data-composer="messenger"]')!
    return {
      doc: document.scrollingElement!.scrollHeight,
      screen: innerHeight,
      field: Math.round(field.getBoundingClientRect().bottom),
      card: Math.round((field.closest('section') ?? field).getBoundingClientRect().bottom),
    }
  })
}

test('a phone chat ends on the screen\'s bottom edge, scrolled to the end, with a bar above it and after', async ({ browser, stand }) => {
  test.setTimeout(90_000)
  const r = await fetch(`${stand.daemonURL}/v1/agents`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ chat: true }) })
  const chat = await r.json() as { session_id: string }
  expect(r.ok, JSON.stringify(chat)).toBe(true)
  const ctx = await browser.newContext({ ...devices['Pixel 7'], viewport: { width: 390, height: 844 }, screen: { width: 390, height: 844 } })
  try {
    const { cwd } = await (await fetch(`${stand.daemonURL}/v1/sessions/${chat.session_id}`)).json() as { cwd: string }
    await seed(stand, chat.session_id, cwd)
    const page = await ctx.newPage()
    await page.addInitScript(() => { localStorage.setItem('caprock.phone.installHint', '1') })
    await page.goto(`${stand.pageURL}/#/chats/${chat.session_id}`)
    await expect(page.getByText('Answer 7.')).toBeVisible({ timeout: 20_000 })
    await expect(page.locator('[data-composer="messenger"]')).toBeVisible()

    // The full-screen chat: nothing of the page under the field.
    await expect.poll(() => atTheEnd(page), { message: 'the chat ends on the bottom edge' })
      .toEqual({ doc: 844, screen: 844, field: 844, card: 844 })

    // A bar above the dashboard (the remote page's switcher is 45 px): the
    // chat starts lower and still ends on the edge. Under the shell's
    // screen-tall minimum the page grew by the bar and scrolled past the field.
    await page.evaluate(() => {
      const bar = document.createElement('div')
      bar.id = 'e2e-bar'
      bar.style.height = '45px'
      document.body.prepend(bar)
    })
    await expect.poll(() => atTheEnd(page), { message: 'a bar above: still on the edge' })
      .toEqual({ doc: 844, screen: 844, field: 844, card: 844 })
    await page.evaluate(() => document.getElementById('e2e-bar')!.remove())
    await expect.poll(() => atTheEnd(page), { message: 'the bar gone: still on the edge' })
      .toEqual({ doc: 844, screen: 844, field: 844, card: 844 })

    // A session's chat: a card with the shell's 12 px margin under it, the
    // page no taller than the screen.
    const s = stand.sessions[0]!
    await page.goto(`${stand.pageURL}/#/session/${s.id}?tab=chat`)
    await expect(page.locator('[data-composer="messenger"]')).toBeVisible({ timeout: 20_000 })
    await expect.poll(async () => { const e = await atTheEnd(page); return { doc: e.doc, card: e.card } }, { message: 'the session card ends 12 px above the edge' })
      .toEqual({ doc: 844, card: 832 })
  } finally {
    await ctx.close()
    await stopAgent(stand.daemonURL, chat.session_id)
  }
})
