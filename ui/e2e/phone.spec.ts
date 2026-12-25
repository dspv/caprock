/**
 * The phone never scrolls sideways and never cuts anything off
 * (.ai/04-ui.md § From a phone, *Nothing wider than the screen*).
 *
 * A real phone profile (isMobile, hasTouch: the layout viewport widens to
 * fit the widest element, as Android Chrome does) at 360, 390 and 430 px, on
 * every phone screen, with content made to be wide: a long URL, a code block
 * with a long line, a wide table, long file paths and long tool lines.
 */
import { spawn, type ChildProcess } from 'node:child_process'
import { closeSync, mkdirSync, openSync, readFileSync, writeFileSync } from 'node:fs'
import net from 'node:net'
import path from 'node:path'
import { devices, type Browser, type Locator, type Page } from '@playwright/test'
import { expect, stopAgent, test, type App } from './fixtures'
import { REPO, UI_DIR, dashboard, freePort, type StandState } from './stand'

const WIDTHS = [360, 390, 430]

const LONG_URL = 'https://github.com/someone/caprock-web/blob/master/docs/' + 'very-long-segment-'.repeat(14) + 'end.md?query=' + 'x'.repeat(80)
const LONG_PATH = '/Users/someone/dev/caprock/.claude/worktrees/' + 'agent-a5b6364f0beb1673c'.repeat(4) + '/ui/src/components/PhoneHome.tsx'
const LONG_WORD = 'Supercalifragilistic'.repeat(12)
const CODE_LINE = 'const result = await fetchEverything({ ' + Array.from({ length: 18 }, (_, i) => `option${i}: "value-${i}"`).join(', ') + ' })'
const TABLE = '| ' + Array.from({ length: 9 }, (_, i) => `Column header ${i}`).join(' | ') + ' |\n|' + ' --- |'.repeat(9) + '\n' +
  Array.from({ length: 3 }, (_, r) => '| ' + Array.from({ length: 9 }, (_, i) => `cell-${r}-${i}-${'wide'.repeat(3)}`).join(' | ') + ' |').join('\n')
const REPLY = [
  `Here is the link: ${LONG_URL}`,
  '',
  `The file is \`${LONG_PATH}\` and the word is ${LONG_WORD}.`,
  '',
  '```ts',
  CODE_LINE,
  CODE_LINE,
  '```',
  '',
  TABLE,
  '',
  `- a list item with ${LONG_URL}`,
  `> a quote with ${LONG_WORD}`,
].join('\n')
const BASH = 'cd ' + LONG_PATH + ' && rg --hidden --glob "!node_modules" "' + 'pattern|'.repeat(30) + '" | head -400'

/** A Claude Code transcript with every kind of wide line, for one session. */
function transcript(sessionId: string, cwd: string): string {
  let n = 0
  const t0 = Date.now() - 60_000
  const base = (type: string, extra: Record<string, unknown>) => {
    n++
    return JSON.stringify({
      isSidechain: false, userType: 'external', entrypoint: 'cli', cwd, sessionId, version: '2.1.296', gitBranch: 'master',
      parentUuid: n > 1 ? `u-${n - 1}` : null, type, uuid: `u-${n}`, timestamp: new Date(t0 + n * 1000).toISOString(), ...extra,
    })
  }
  const usage = { input_tokens: 10, output_tokens: 20, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, service_tier: 'standard' }
  const asst = (id: string, content: unknown[]) => base('assistant', {
    requestId: `req-${id}`, message: { model: 'claude-sonnet-4-6', id: `msg-${id}`, type: 'message', role: 'assistant', content, usage },
  })
  return [
    base('user', { promptId: 'p-1', message: { role: 'user', content: [{ type: 'text', text: `Please read ${LONG_URL} and ${LONG_PATH}, then ${LONG_WORD}` }] } }),
    asst('1', [{ type: 'text', text: REPLY }]),
    asst('2', [{ type: 'tool_use', id: 'tu-1', name: 'Bash', input: { command: BASH, description: 'Search ' + LONG_PATH } }]),
    base('user', { message: { role: 'user', content: [{ type: 'tool_result', tool_use_id: 'tu-1', content: (LONG_PATH + ':12: ' + CODE_LINE + '\n').repeat(4) }] } }),
    asst('3', [{ type: 'tool_use', id: 'tu-2', name: 'Read', input: { file_path: LONG_PATH } }]),
    base('user', { message: { role: 'user', content: [{ type: 'tool_result', tool_use_id: 'tu-2', content: CODE_LINE }] } }),
    asst('4', [{ type: 'tool_use', id: 'tu-3', name: 'Edit', input: { file_path: LONG_PATH, old_string: CODE_LINE, new_string: CODE_LINE + ' // changed' } }]),
    base('user', { message: { role: 'user', content: [{ type: 'tool_result', tool_use_id: 'tu-3', content: 'The file ' + LONG_PATH + ' has been updated.' }] } }),
    asst('5', [{ type: 'tool_use', id: 'tu-4', name: 'mcp__' + 'playbookserver'.repeat(4) + '__computer', input: { action: LONG_WORD } }]),
    base('user', { message: { role: 'user', content: [{ type: 'tool_result', tool_use_id: 'tu-4', content: 'ok' }] } }),
    asst('6', [{ type: 'text', text: REPLY }]),
  ].join('\n') + '\n'
}

async function seed(stand: StandState, id: string, cwd: string): Promise<void> {
  const dir = path.join(stand.dir, 'home', '.claude', 'projects', cwd.replace(/[^A-Za-z0-9]/g, '-'))
  mkdirSync(dir, { recursive: true })
  // The tailer watches a new directory once it sees it made; a file written
  // after that is read at once, one written with it only on the next rescan.
  await new Promise((r) => setTimeout(r, 1000))
  writeFileSync(path.join(dir, `${id}.jsonl`), transcript(id, cwd))
}

interface Measure { w: number; inner: number; client: number; scroll: number; cut: string[]; sideways: string[]; zoom: string[] }

/**
 * What sticks out past the screen's right edge: the page's scroll width,
 * the layout viewport (which a mobile browser widens to fit), and every
 * element whose right edge passes `w` and is not inside a box that clips or
 * scrolls it within the screen (a code block scrolls in its own frame).
 */
async function measure(page: Page, w: number): Promise<Measure> {
  return page.evaluate((w) => {
    const clippedWithin = (el: Element): boolean => {
      for (let p = el.parentElement; p && p !== document.body; p = p.parentElement) {
        const cs = getComputedStyle(p)
        if (cs.overflowX !== 'visible' && p.getBoundingClientRect().right <= w + 0.5) return true
      }
      return false
    }
    const cut = [...document.querySelectorAll('body *')]
      .filter((el) => {
        const r = el.getBoundingClientRect()
        if (r.width <= 0 || r.height <= 0 || r.right <= w + 0.5) return false
        const cs = getComputedStyle(el)
        if (cs.visibility === 'hidden') return false
        return !clippedWithin(el)
      })
      .slice(0, 12)
      .map((el) => {
        const cls = typeof el.className === 'string' ? el.className.slice(0, 70) : ''
        const label = el.getAttribute('aria-label') ?? (el.textContent ?? '').trim().slice(0, 40)
        return `${el.tagName.toLowerCase()}.${cls} "${label}" right=${Math.round(el.getBoundingClientRect().right)}`
      })
    // A box that scrolls sideways is a sideways scroll on a phone too, unless
    // it is a code block, a table or a terminal, which scroll in their frame.
    const own = (el: Element) => el.matches('pre, pre *, table, [data-scroll-x], .xterm, .xterm *') || !!el.querySelector(':scope > pre, :scope > table')
    const sideways = [...document.querySelectorAll('body, body *')]
      .filter((el) => {
        const cs = getComputedStyle(el)
        return (cs.overflowX === 'auto' || cs.overflowX === 'scroll') && el.scrollWidth > el.clientWidth + 1 && el.clientWidth > 0 && !own(el)
      })
      .slice(0, 12)
      .map((el) => {
        const cls = typeof el.className === 'string' ? el.className.slice(0, 70) : ''
        return `${el.tagName.toLowerCase()}.${cls} [${el.getAttribute('aria-label') ?? el.getAttribute('role') ?? ''}] scrollWidth=${el.scrollWidth} clientWidth=${el.clientWidth}`
      })
    // iOS zooms the page in on a field whose text is under 16px, and the
    // zoomed page then pans sideways until pinched back.
    const zoom = [...document.querySelectorAll('input:not([type=hidden]):not([type=file]):not([type=checkbox]):not([type=radio]):not([type=range]), textarea, select, [contenteditable=true]')]
      .filter((el) => el.getBoundingClientRect().width > 0 && parseFloat(getComputedStyle(el).fontSize) < 16)
      .map((el) => `${el.tagName.toLowerCase()}[${el.getAttribute('aria-label') ?? el.getAttribute('placeholder') ?? ''}] ${getComputedStyle(el).fontSize}`)
    return {
      sideways, zoom,
      w, inner: window.innerWidth, client: document.documentElement.clientWidth,
      scroll: document.scrollingElement!.scrollWidth, cut,
    }
  }, w)
}

async function phone(browser: Browser, width: number): Promise<{ page: Page; close: () => Promise<void> }> {
  const ctx = await browser.newContext({
    ...devices['Pixel 7'],
    viewport: { width, height: 800 },
    screen: { width, height: 800 },
  })
  const page = await ctx.newPage()
  return { page, close: () => ctx.close() }
}

// Owner, 2026-10-21: the phone home's folds, the Limits line and the filled
// New chat, folded and unfolded, at the three common phone widths.
test('the phone home folds and its Limits line fit at 360, 390 and 412 px', async ({ browser, stand }) => {
  test.setTimeout(180_000)
  // Plan windows as Claude Code's status line sends them, with the daemon's own token.
  const { token } = JSON.parse(readFileSync(path.join(stand.dir, 'data', 'runtime.json'), 'utf8')) as { token: string }
  const resets = Math.floor(Date.now() / 1000)
  const sl = await fetch(`${stand.daemonURL}/v1/statusline`, {
    method: 'POST', headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
    body: JSON.stringify({ session_id: 'e2e-limits', five_hour: { used_percentage: 96, resets_at: resets + 80 * 60 }, seven_day: { used_percentage: 83, resets_at: resets + 3 * 86_400 } }),
  })
  expect(sl.ok, `statusline ${sl.status}`).toBe(true)
  const inbox = await fetch(`${stand.daemonURL}/v1/inbox`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ text: `Saved for later: ${LONG_URL}` }),
  })
  expect(inbox.ok).toBe(true)
  const problems: string[] = []
  for (const width of [360, 390, 412]) {
    for (const [name, folds] of [['folded', null], ['unfolded', { continue: false, releases: false, saved: false }]] as const) {
      const { page, close } = await phone(browser, width)
      page.setDefaultTimeout(5000)
      try {
        await page.addInitScript((f) => {
          localStorage.setItem('caprock.phone.installHint', '1')
          if (f) localStorage.setItem('caprock.phone.folds', JSON.stringify(f))
        }, folds)
        await page.goto(`${stand.pageURL}/#/`)
        await expect(page.locator('[data-phone-limits]')).toContainText('5h 96%', { timeout: 15_000 })
        await expect(page.locator('[data-phone-limits]')).toContainText('week 83%')
        await expect(page.getByRole('link', { name: 'New chat', exact: true })).toBeVisible()
        await expect(page.getByRole('button', { name: 'New agent', exact: true })).toBeVisible()
        await expect(page.getByRole('button', { name: /^Saved/ })).toHaveAttribute('aria-expanded', folds ? 'true' : 'false')
        await page.waitForTimeout(500)
        const m = await measure(page, width)
        await page.screenshot({ path: test.info().outputPath(`home-${name}-${width}.png`), fullPage: true })
        if (m.scroll > width || m.inner > width || m.client > width || m.cut.length || m.sideways.length || m.zoom.length) {
          problems.push(`${width} ${name}: scroll=${m.scroll} inner=${m.inner} ${[...m.cut, ...m.sideways, ...m.zoom].join(' | ')}`)
        }
      } finally {
        await close()
      }
    }
  }
  expect(problems).toEqual([])
})

// Every screen is opened once, at the widest width, and measured there, then
// at each narrower width by resizing the open page: as a fresh page per width
// it opened each of 27 screens three times, 3.2 min of CI's 15 as one test
// (2026-12-03). Widest first, so a box sized once at load and never again is
// measured against a narrower screen than it was sized for, and shows as cut.
// A screen whose open menu or sheet a resize closes (RowMenu, PhoneEnd and
// GapMark shut on resize) is reopened at that width, so every width still
// measures what the old fresh page did.
test('the phone never scrolls sideways or cuts anything off at 360, 390 and 430 px', async ({ app, browser, stand }) => {
  test.setTimeout(300_000)
  await neverSideways(app, browser, stand)
})

/**
 * What a resize can shut on its own: the route, and every open menu, sheet,
 * dialog, listbox, tooltip and expanded control. Equal before and after a
 * resize means the page still shows the screen the test opened.
 */
function overlays(page: Page): Promise<string> {
  return page.evaluate(() => {
    const open = [...document.querySelectorAll('[role=dialog], [role=alertdialog], [role=menu], [role=listbox], [role=tooltip], [aria-modal=true], [aria-expanded=true]')]
      .filter((el) => { const r = el.getBoundingClientRect(); return r.width > 0 && r.height > 0 })
      .map((el) => `${el.getAttribute('role') ?? el.tagName.toLowerCase()}:${el.getAttribute('aria-label') ?? ''}`)
    return `${location.hash} ${open.join(',')}`
  })
}

async function neverSideways(app: App, browser: Browser, stand: StandState): Promise<void> {
  const s = app.session('alpha')
  // A chat, as the phone starts one, with the same wide transcript.
  const r = await fetch(`${stand.daemonURL}/v1/agents`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ chat: true }),
  })
  const chat = await r.json() as { session_id: string; cwd?: string }
  expect(r.ok, JSON.stringify(chat)).toBe(true)
  // Home's Continue mirrors the computer's tab strip: the report of the
  // desktop page whose list changed last (PUT /v1/tabs, lib/reportTabs.ts).
  // Every spec before this one that opens the app leaves its last strip there
  // — often empty, or sessions it has since ended — so after them Continue
  // had no row and "home, row menu" found no ⋯ to open; alone, no strip was
  // known and Continue listed the live sessions. The computer's strip is this
  // test's own: the stand's sessions, as a viewer of its own reports them.
  const tabs = (sessions: string[]) => fetch(`${stand.daemonURL}/v1/tabs`, {
    method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ viewer: 'e2e-phone-spec', sessions }),
  })
  const strip = await (await fetch(`${stand.daemonURL}/v1/tabs`)).json() as { known: boolean; sessions: string[] }
  expect((await tabs(stand.sessions.map((x) => x.id))).ok, 'the computer reports its tabs').toBe(true)
  try {
    const cdetail = await (await fetch(`${stand.daemonURL}/v1/sessions/${chat.session_id}`)).json() as { cwd: string }
    await seed(stand, s.id, s.cwd)
    await seed(stand, chat.session_id, cdetail.cwd)
    await expect.poll(async () => {
      const ev = await (await fetch(`${stand.daemonURL}/v1/sessions/${s.id}/events?newest=1&limit=50`)).json() as unknown
      return Array.isArray(ev) ? ev.length : 0
    }, { timeout: 20_000, message: 'the transcript was ingested' }).toBeGreaterThan(5)
    // Long names, files the chat wrote with long names and wide contents, and
    // an Inbox note that is one long link, as a phone's Share leaves one.
    const put = (p: string, body: unknown, method = 'POST') => fetch(`${stand.daemonURL}${p}`, {
      method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
    })
    expect((await put(`/v1/sessions/${s.id}/name`, { name: `e2e alpha ${LONG_WORD}` }, 'PUT')).ok).toBe(true)
    const fname = `report-${'quarterly-numbers-'.repeat(6)}final.md`
    writeFileSync(path.join(cdetail.cwd, fname), `# Report\n\n${REPLY}\n`)
    writeFileSync(path.join(cdetail.cwd, 'wide.csv'), Array.from({ length: 4 }, (_, r) => Array.from({ length: 14 }, (_, i) => `value-${r}-${i}-${LONG_WORD.slice(0, 20)}`).join(',')).join('\n'))
    expect((await put('/v1/inbox', { text: `Read later: ${LONG_URL}` })).ok).toBe(true)
    const tap = (name: string | RegExp, role: 'button' | 'link' | 'tab' | 'menuitem' = 'button') => async (p: Page) => {
      await p.getByRole(role, { name }).first().click()
      await p.waitForTimeout(400)
    }
    const typeLong = async (p: Page) => {
      const f = p.getByRole('textbox', { name: 'Type to the session' }).first()
      await f.click()
      await f.fill(`Please look at ${LONG_URL} and ${LONG_PATH} ${LONG_WORD}`)
    }

    const screens: { name: string; hash: string; ready?: (p: Page) => Promise<void> }[] = [
      // The install hint shows once, over the top of Home.
      { name: 'home', hash: '#/', ready: async (p) => { await p.evaluate(() => localStorage.setItem('caprock.phone.installHint', '1')) } },
      { name: 'home, no hint', hash: '#/' },
      { name: 'home, chats open', hash: '#/', ready: async (p) => { await p.getByRole('button', { name: /^Chats/ }).click() } },
      { name: 'home, more menu', hash: '#/', ready: tap('More') },
      { name: 'home, new agent', hash: '#/', ready: tap('New agent') },
      { name: 'home, new agent, more', hash: '#/', ready: async (p) => { await tap('New agent')(p); await tap(/^More: another folder/)(p) } },
      { name: 'home, row menu', hash: '#/', ready: async (p) => {
        const cont = p.locator('section[aria-label="Continue"][data-continue-source="tabs"]')
        await expect(cont.locator(`[data-continue-row="${s.id}"]`)).toBeVisible()
        await cont.getByRole('button', { name: /more|⋯|actions/i }).first().click()
        await p.waitForTimeout(400)
      } },
      { name: 'full dashboard', hash: '#/home' },
      { name: 'chats', hash: '#/chats' },
      { name: 'new chat', hash: '#/chats/new' },
      { name: 'new chat, typing a long line', hash: '#/chats/new', ready: typeLong },
      { name: 'new chat, plus menu', hash: '#/chats/new', ready: tap(/^More: attach/) },
      { name: 'chat', hash: `#/chats/${chat.session_id}` },
      { name: 'chat, more sheet', hash: `#/chats/${chat.session_id}`, ready: tap('More') },
      { name: 'chat, files sheet', hash: `#/chats/${chat.session_id}`, ready: tap(/^Files/) },
      { name: 'chat, markdown file', hash: `#/chats/${chat.session_id}`, ready: async (p) => { await tap(/^Files/)(p); await tap(/report-quarterly/)(p) } },
      { name: 'chat, csv file', hash: `#/chats/${chat.session_id}`, ready: async (p) => { await tap(/^Files/)(p); await tap(/wide\.csv/)(p) } },
      { name: 'chat, plus menu', hash: `#/chats/${chat.session_id}`, ready: tap(/^More: attach/) },
      { name: 'chat, keys open', hash: `#/chats/${chat.session_id}`, ready: async (p) => { await tap(/^More: attach/)(p); await tap(/^Keys/, 'menuitem')(p) } },
      { name: 'chat, typing a long line', hash: `#/chats/${chat.session_id}`, ready: typeLong },
      { name: 'chat, long message queued', hash: `#/chats/${chat.session_id}`, ready: async (p) => { await typeLong(p); await tap(/^Send$/)(p); await p.waitForTimeout(800) } },
      { name: 'session chat', hash: `#/session/${s.id}?tab=chat` },
      { name: 'session, other views', hash: `#/session/${s.id}?tab=chat`, ready: tap(/other views|Other views/, 'tab') },
      { name: 'session, details', hash: `#/session/${s.id}?tab=chat`, ready: tap(/session details/) },
      { name: 'session, end sheet', hash: `#/session/${s.id}?tab=chat`, ready: tap(/^End /) },
      { name: 'session, typing', hash: `#/session/${s.id}?tab=chat`, ready: typeLong },
      { name: 'session terminal', hash: `#/session/${s.id}?tab=terminal` },
      { name: 'session timeline', hash: `#/session/${s.id}?tab=timeline` },
      { name: 'settings', hash: '#/settings' },
      { name: 'settings, search', hash: '#/settings', ready: async (p) => { await p.getByRole('searchbox', { name: 'Search settings' }).fill('sleep'); await p.waitForTimeout(300) } },
      { name: 'settings agents', hash: '#/settings/agents' },
      { name: 'settings devices', hash: '#/settings/devices' },
      { name: 'settings apps', hash: '#/settings/apps' },
      { name: 'settings 2nd brain', hash: '#/settings/second-brain' },
      { name: 'settings look', hash: '#/settings/look' },
      { name: 'settings updates', hash: '#/settings/updates' },
      { name: 'settings all', hash: '#/settings/all' },
      { name: 'settings phone', hash: '#/settings/phone' },
      { name: 'cost', hash: '#/cost' },
      { name: 'history', hash: '#/history' },
    ]
    const problems: string[] = []
    const widest = [...WIDTHS].sort((a, b) => b - a)
    const top = Math.max(...WIDTHS)
    const { page, close } = await phone(browser, top)
    page.setDefaultTimeout(5000)
    /** Opens the screen fresh at the page's current width; false when it could not get ready. */
    const open = async (sc: typeof screens[number], width: number): Promise<boolean> => {
      await page.goto('about:blank')
      await page.goto(`${stand.pageURL}/${sc.hash}`)
      await page.waitForLoadState('networkidle').catch(() => {})
      await page.waitForTimeout(600)
      if (sc.ready) {
        try { await sc.ready(page) } catch (e) { problems.push(`${width} ${sc.name}: could not get ready: ${String(e).split('\n')[0]}`); return false }
      }
      await page.waitForTimeout(300)
      return true
    }
    try {
      for (const sc of screens) {
        await page.setViewportSize({ width: top, height: 800 })
        if (!(await open(sc, top))) continue
        const opened = await overlays(page)
        for (const width of widest) {
          if (width !== top) {
            await page.setViewportSize({ width, height: 800 })
            await page.waitForTimeout(300)
            // The resize shut what the screen opened: open it again at this width.
            const now = await overlays(page)
            if (now !== opened) {
              console.log(`${width} ${sc.name}: reopened, the resize changed "${opened}" to "${now}"`)
              if (!(await open(sc, width))) continue
            }
          }
          const m = await measure(page, width)
          await page.screenshot({ path: test.info().outputPath(`${sc.name.replace(/\W+/g, '-')}-${width}.png`) })
          const bad = m.scroll > width || m.inner > width || m.client > width || m.cut.length > 0 || m.sideways.length > 0 || m.zoom.length > 0
          console.log(`${width} ${sc.name}: inner=${m.inner} client=${m.client} scroll=${m.scroll}${m.cut.length ? '\n  cut ' + m.cut.join('\n  cut ') : ''}${m.sideways.length ? '\n  scrolls ' + m.sideways.join('\n  scrolls ') : ''}${m.zoom.length ? '\n  zoom ' + m.zoom.join('\n  zoom ') : ''}`)
          if (bad) problems.push(`${width} ${sc.name}: scroll=${m.scroll} inner=${m.inner} ${[...m.cut, ...m.sideways, ...m.zoom].join(' | ')}`)
        }
      }
    } finally {
      await close()
    }
    expect(problems).toEqual([])
  } finally {
    // The chat is this test's (rule 7): left live, it was in every later spec's lists.
    await stopAgent(stand.daemonURL, chat.session_id)
    // Alpha is the stand's, shared: put its name back. Left long, every later
    // spec that names alpha by s.name read a different title (2026-12-01:
    // view-icon-no-deck expected "Ask e2e alpha to fix #9 CI?").
    await fetch(`${stand.daemonURL}/v1/sessions/${s.id}/name`, {
      method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: s.name }),
    })
    // The strip the phone mirrored before, given back; when none was known,
    // the stand's own sessions stay, which no later spec ends.
    if (strip.known) await tabs(strip.sessions).catch(() => {})
  }
}

test('a link in a chat reply can be tapped on a phone, and a long one wraps, at 360, 390 and 412 px', async ({ browser, stand }) => {
  test.setTimeout(180_000)
  const r = await fetch(`${stand.daemonURL}/v1/agents`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ chat: true }),
  })
  const chat = await r.json() as { session_id: string }
  expect(r.ok, JSON.stringify(chat)).toBe(true)
  try {
    const { cwd } = await (await fetch(`${stand.daemonURL}/v1/sessions/${chat.session_id}`)).json() as { cwd: string }
    const ARTIFACT = 'https://claude.ai/artifact/XUWK6T8BAtS4msXnSYrbyY'
    const COMMENT = 'https://github.com/dspv/caprock/pull/768#issuecomment-6322183824'
    const reply = `Published: ${ARTIFACT}. The PR comment is ${COMMENT}, and the long one (${LONG_URL}).`
    const dir = path.join(stand.dir, 'home', '.claude', 'projects', cwd.replace(/[^A-Za-z0-9]/g, '-'))
    mkdirSync(dir, { recursive: true })
    await new Promise((res) => setTimeout(res, 1000))
    const line = (type: string, n: number, extra: Record<string, unknown>) => JSON.stringify({
      isSidechain: false, userType: 'external', entrypoint: 'cli', cwd, sessionId: chat.session_id, version: '2.1.296', gitBranch: 'master',
      parentUuid: n > 1 ? `l-${n - 1}` : null, type, uuid: `l-${n}`, timestamp: new Date(Date.now() - 30_000 + n * 1000).toISOString(), ...extra,
    })
    const usage = { input_tokens: 1, output_tokens: 1, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, service_tier: 'standard' }
    writeFileSync(path.join(dir, `${chat.session_id}.jsonl`), [
      line('user', 1, { promptId: 'p-1', message: { role: 'user', content: [{ type: 'text', text: 'where is it?' }] } }),
      line('assistant', 2, { requestId: 'req-l', message: { model: 'claude-sonnet-4-6', id: 'msg-l', type: 'message', role: 'assistant', content: [{ type: 'text', text: reply }], usage } }),
    ].join('\n') + '\n')

    for (const width of [360, 390, 412]) {
      const { page, close } = await phone(browser, width)
      // Nothing leaves the machine: the tapped address is answered here.
      await page.context().route(/^https:\/\/(claude\.ai|github\.com)\//, (route) => route.fulfill({ status: 200, contentType: 'text/html', body: '<title>opened</title>' }))
      try {
        await page.goto(`${stand.pageURL}/#/chats/${chat.session_id}`)
        // By its href: the ↗ mark (design/tokens.css) is part of the link's name.
        const link = page.locator(`a[href="${ARTIFACT}"]`)
        await expect(link).toBeVisible({ timeout: 20_000 })
        await expect(link).toHaveAttribute('href', ARTIFACT)
        await expect(link).toHaveAttribute('target', '_blank')
        await expect(page.getByRole('link', { name: new RegExp(`^${COMMENT.replace(/[.?#/]/g, '\\$&')}`) })).toHaveAttribute('href', COMMENT)
        await expect(page.locator(`a[href="${LONG_URL}"]`)).toHaveText(LONG_URL)
        const m = await measure(page, width)
        expect(m.scroll, `${width}: ${m.cut.join(' | ')}`).toBeLessThanOrEqual(width)
        expect(m.cut, `${width}`).toEqual([])
        const [opened] = await Promise.all([page.context().waitForEvent('page'), link.tap()])
        await opened.waitForLoadState()
        expect(opened.url()).toBe(ARTIFACT)
        await opened.close()
      } finally {
        await close()
      }
    }
  } finally {
    // The chat is this test's (rule 7): left live, it was in every later spec's lists.
    await stopAgent(stand.daemonURL, chat.session_id)
  }
})

/** A notch for the test: the raw top inset (design/tokens.css `--inset-top`), which headless Chromium reports as 0. */
const NOTCH = 47

async function edges(l: Locator): Promise<{ top: number; bottom: number; pad: number }> {
  return l.evaluate((el) => {
    const r = el.getBoundingClientRect()
    return { top: Math.round(r.top), bottom: Math.round(r.bottom), pad: Math.round(parseFloat(getComputedStyle(el).paddingTop)) }
  })
}

function listening(port: number): Promise<boolean> {
  return new Promise((resolve) => {
    const c = net.connect(port, '127.0.0.1')
    c.once('connect', () => { c.destroy(); resolve(true) })
    c.once('error', () => resolve(false))
  })
}

async function until(what: string, ms: number, ok: () => Promise<boolean>): Promise<void> {
  const end = Date.now() + ms
  for (;;) {
    try {
      if (await ok()) return
    } catch { /* not yet */ }
    if (Date.now() > end) throw new Error(`${what}: not within ${ms} ms`)
    await new Promise((r) => setTimeout(r, 200))
  }
}

// Owner, 2026-12-17: on the iPhone app, once a second computer was paired,
// the computer switcher (the remote page's machine bar) sat under the status
// bar and the phone home's header under it padded itself for the status bar
// again — an empty band between them. The topmost bar pays the inset, once
// (lib/topbar.ts). The real phone page, paired through a local relay, with
// a notch given through --inset-top.
test('the top safe area is paid once: switcher, then header, no band between, at 390 px', async ({ browser, stand }) => {
  test.setTimeout(240_000)
  const exe = process.platform === 'win32' ? '.exe' : ''
  const caprock = path.join(REPO, 'bin', `caprock${exe}`)
  const out = path.join(stand.dir, 'ui-remote-switcher')
  dashboard(out, 'remote')
  const rport = await freePort()
  const pport = await freePort()
  const relayURL = `ws://127.0.0.1:${rport}`
  const pageURL = `http://127.0.0.1:${pport}`
  const daemon = (method: string, p: string, body?: unknown) => fetch(`${stand.daemonURL}${p}`, {
    method, headers: { 'Content-Type': 'application/json' }, body: body === undefined ? undefined : JSON.stringify(body),
  })
  const deviceIds = async () => ((await (await daemon('GET', '/v1/pair/state')).json() as { devices?: { id: string }[] }).devices ?? []).map((d) => d.id)
  const before = new Set(await deviceIds())
  let relay: ChildProcess | undefined
  let preview: ChildProcess | undefined
  const stop = (p: ChildProcess | undefined) => { if (p && p.exitCode === null && p.signalCode === null) p.kill('SIGTERM') }
  const ctx = await browser.newContext({ ...devices['Pixel 7'], viewport: { width: 390, height: 844 }, screen: { width: 390, height: 844 } })
  await ctx.addInitScript((px) => {
    const set = () => document.documentElement.style.setProperty('--inset-top', `${px}px`)
    if (document.documentElement) set()
    else document.addEventListener('DOMContentLoaded', set)
  }, NOTCH)
  const shot = async (page: Page, name: string) => {
    await page.screenshot({ path: test.info().outputPath(`${name}.png`) })
    if (process.env.CAPROCK_E2E_SHOTS) {
      mkdirSync(process.env.CAPROCK_E2E_SHOTS, { recursive: true })
      await page.screenshot({ path: path.join(process.env.CAPROCK_E2E_SHOTS, `${name}.png`) })
    }
  }
  try {
    const rlog = openSync(path.join(stand.dir, 'relay-switcher.log'), 'a')
    // env -i: the relay sees nothing of the caller's environment.
    relay = spawn('env', ['-i', `HOME=${path.join(stand.dir, 'home')}`, `TMPDIR=${path.join(stand.dir, 'tmp')}`, caprock, 'remote', 'relay', '--addr', `127.0.0.1:${rport}`],
      { stdio: ['ignore', rlog, rlog] })
    closeSync(rlog)
    await until('relay listening', 15_000, () => listening(rport))
    const plog = openSync(path.join(stand.dir, 'preview-switcher.log'), 'a')
    preview = spawn(path.join(UI_DIR, 'node_modules', '.bin', 'vite'), ['preview', '--outDir', out, '--host', '127.0.0.1', '--port', String(pport), '--strictPort', '--bypass-lock'],
      { cwd: UI_DIR, env: { ...process.env, CAPROCK_DAEMON_URL: stand.daemonURL }, stdio: ['ignore', plog, plog] })
    closeSync(plog)
    await until('the phone page is served', 20_000, async () => (await fetch(`${pageURL}/favicon.svg`)).ok)
    expect((await daemon('POST', '/v1/pair/remote', { on: true, relay: relayURL, app: `${pageURL}/` })).ok).toBe(true)
    await until('the computer waits at the relay', 20_000, async () => {
      const st = await (await daemon('GET', '/v1/pair/state')).json() as { remote?: { status?: string } }
      return st.remote?.status === 'online'
    })
    const code = await (await daemon('POST', '/v1/pair/code')).json() as { remote?: { link?: string } }
    expect(code.remote?.link, 'the daemon hands out a link through the relay').toBeTruthy()

    const page = await ctx.newPage()
    await page.goto(code.remote!.link!)
    await page.getByRole('button', { name: 'Open sessions' }).click({ timeout: 30_000 })
    const switcher = page.locator('[data-machine-bar]')
    const header = page.locator('header[data-phone-bar]')

    // One computer: no switcher, and the header pays the inset itself.
    await page.goto(`${pageURL}/#/`)
    await expect(header).toBeVisible({ timeout: 30_000 })
    await expect(switcher).toHaveCount(0)
    const alone = await edges(header)
    expect(alone.top, 'the header is the first thing on the screen').toBe(0)
    expect(alone.pad, 'and clears the notch').toBe(NOTCH)
    await shot(page, 'switcher-gap-one-computer')

    // Two computers: the switcher pays the inset, the header starts at its bottom.
    await page.evaluate(() => {
      const ms = JSON.parse(localStorage.getItem('caprock.remote.machines') ?? '[]') as Record<string, unknown>[]
      ms.push({ ...ms[0], id: 'S'.repeat(43), key: 'K'.repeat(43), name: 'Studio Mac', token: 'e2e' })
      localStorage.setItem('caprock.remote.machines', JSON.stringify(ms))
    })
    await page.reload()
    await expect(header).toBeVisible({ timeout: 30_000 })
    await expect(switcher).toBeVisible()
    const bar = await edges(switcher)
    const under = await edges(header)
    await shot(page, 'switcher-gap-two-computers')
    expect(bar.top, 'the switcher is the first thing on the screen').toBe(0)
    expect(bar.pad, 'and clears the notch').toBe(NOTCH)
    expect(under.top, `the header starts at the switcher's bottom (${bar.bottom})`).toBe(bar.bottom)
    expect(under.pad, 'and does not clear the notch again').toBeLessThan(NOTCH)
    const m = await measure(page, 390)
    expect(m.scroll, m.cut.join(' | ')).toBeLessThanOrEqual(390)
    expect(m.cut).toEqual([])
    // Scrolled, the header sticks under the switcher, not behind it.
    await page.evaluate(() => window.scrollTo(0, 600))
    if (await page.evaluate(() => window.scrollY > 0)) {
      expect((await edges(header)).top, 'stuck under the switcher').toBe(bar.bottom)
    }
    await page.evaluate(() => window.scrollTo(0, 0))

    // A full-screen chat under the switcher starts at its bottom too.
    await page.goto(`${pageURL}/#/chats/new`)
    const chatHead = page.locator('main header').first()
    await expect(chatHead).toBeVisible({ timeout: 30_000 })
    await expect(switcher).toBeVisible()
    const chat = await edges(chatHead)
    await shot(page, 'switcher-gap-new-chat')
    expect(chat.top, 'the chat header starts at the switcher bottom').toBe((await edges(switcher)).bottom)
    expect(chat.pad).toBe(0)
    // And it ends where the screen does: the shell's screen-tall minimum,
    // drawn under the switcher, made the page taller by the switcher and the
    // chat's field rose that far, scrolled to the end (owner, 2026-12-25, on
    // the iPhone app; phone-composer-bottom.spec.ts).
    await page.evaluate(() => window.scrollTo(0, document.scrollingElement!.scrollHeight))
    await expect.poll(() => chatHead.evaluate((el) => ({
      doc: document.scrollingElement!.scrollHeight,
      chat: Math.round(el.parentElement!.getBoundingClientRect().bottom),
    })), { message: 'the page is the screen, the chat ends on its bottom edge' }).toEqual({ doc: 844, chat: 844 })

    // The second computer forgotten: the switcher goes, the header pays the inset again.
    await page.goto(`${pageURL}/#/`)
    await expect(switcher).toBeVisible({ timeout: 30_000 })
    await switcher.getByRole('button').first().click()
    await switcher.getByRole('button', { name: 'Forget Studio Mac on this phone' }).click()
    await expect(header).toBeVisible({ timeout: 30_000 })
    await expect(switcher).toHaveCount(0, { timeout: 30_000 })
    const back = await edges(header)
    expect(back.top).toBe(0)
    expect(back.pad).toBe(NOTCH)
  } finally {
    await ctx.close()
    for (const id of await deviceIds().catch(() => [] as string[])) {
      if (!before.has(id)) await daemon('DELETE', `/v1/pair/devices/${id}`).catch(() => {})
    }
    await daemon('POST', '/v1/pair/remote', { on: false }).catch(() => {})
    stop(preview)
    stop(relay)
  }
})
