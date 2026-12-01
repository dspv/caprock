/**
 * A terminal stays right across tab switches, the window going out of sight
 * and its WebGL context going (.ai/04-ui.md § The app workspace, *Terminal*).
 * The fake claude's `agents` command redraws a live subagent list in place
 * the way Claude Code's renderer does (testdata/fakeclaude/agents.go): a
 * terminal that parsed every byte in order shows one copy of it, and a
 * terminal that draws what it parsed shows the same pixels after every row
 * is drawn again.
 *
 * Every test drives sessions of its own and stops them: the list's repaint
 * clears the viewport and scrolls `fake-claude ready` out of the terminal,
 * which on the stand's shared alpha and beta broke any later spec that
 * waits on that line (limits-right-panel.spec.ts passed only by coming
 * first alphabetically; 2026-12-01).
 */
import type { Page } from '@playwright/test'
import { App, expect, shellIds, stopAgent, test } from './fixtures'

type Bench = { __caprockBench: { terms: Map<string, unknown> } }

/**
 * The list's rows on screen: the viewport only, as the scrollback above it
 * can hold an earlier run's rows replayed from the ring when a page attaches
 * (the ring starts mid-frame).
 */
async function listRows(page: Page, id: string, tag: string): Promise<string[]> {
  return page.evaluate(([sid, tag]) => {
    type Line = { translateToString(trim: boolean): string }
    type Term = { rows: number; buffer: { active: { baseY: number; getLine(i: number): Line | undefined } } }
    const t = (window as unknown as Bench).__caprockBench.terms.get(sid) as Term | undefined
    if (!t) return []
    const b = t.buffer.active
    const rows: string[] = []
    for (let i = b.baseY; i < b.baseY + t.rows; i++) {
      const s = b.getLine(i)?.translateToString(true) ?? ''
      if (s.includes('subagent-') && s.trimEnd().endsWith(` ${tag}`)) rows.push(s.trim())
    }
    return rows
  }, [id, tag] as const)
}

async function dump(page: Page, id: string, tag: string): Promise<void> {
  if (!process.env.REDRAW_DEBUG) return
  const v = await page.evaluate((sid) => {
    type Line = { translateToString(trim: boolean): string }
    type Term = { cols: number; rows: number; buffer: { active: { baseY: number; viewportY: number; cursorY: number; getLine(i: number): Line | undefined } } }
    const t = (window as unknown as Bench).__caprockBench.terms.get(sid) as Term
    const b = t.buffer.active
    const out: string[] = [`${t.cols}x${t.rows} base=${b.baseY} vp=${b.viewportY} cy=${b.cursorY}`]
    for (let i = b.baseY; i < b.baseY + t.rows; i++) { const l = b.getLine(i)?.translateToString(true) ?? ''; if (l) out.push(`${i - b.baseY}: ${l.slice(0, 70)}`) }
    return out.join('\n')
  }, id)
  console.log(`--- ${tag}\n${v}`)
}

// Each scenario runs an animation for several seconds; a slow runner needs room.
test.describe.configure({ timeout: 90_000 })

test.beforeEach(async ({ page }) => {
  const rate = Number(process.env.REDRAW_THROTTLE ?? 0)
  if (rate > 1) await (await page.context().newCDPSession(page)).send('Emulation.setCPUThrottlingRate', { rate })
})

/** The last frame of `agents n tag`: two rows, nothing left of the others. */
const lastFrame = (n: number, tag: string) => [`⎿ subagent-1 step ${n} ${tag}`, `⎿ subagent-2 step ${n} ${tag}`]

/**
 * Starts `agents n` under a tag of its own and returns the tag. The tag is
 * what tells this run from an earlier test's on the same session: a page
 * that attaches is replayed the ring, which starts mid-frame, and the fake
 * claude idle at its prompt redraws nothing on the attach's repaint (Claude
 * Code clears its viewport on every resize), so an earlier run's rows,
 * and its `agents-done` line, can still be on screen. Seen on the CI
 * runner, and here under a 6x CPU throttle.
 */
/** Waits for the run's done line, with room for a slow runner. */
async function waitDone(app: App, id: string, line: string): Promise<void> {
  await expect.poll(() => app.termText(id), { message: `terminal shows ${line}`, timeout: 30_000 }).toContain(line)
}

let runs = 0
async function runAgents(page: Page, n: number): Promise<string> {
  const tag = `r${++runs}x${Math.random().toString(36).slice(2, 7)}`
  await type(page, `agents ${n} ${tag}`)
  return tag
}

/**
 * Out of sight and back, as a covered or minimised window is (lib/visible):
 * the visibility the page reads, and no animation frame while hidden.
 */
async function setHidden(page: Page, hidden: boolean): Promise<void> {
  await page.evaluate((h) => {
    const w = window as unknown as { __vis?: string; __rafq?: FrameRequestCallback[] }
    if (w.__vis === undefined) {
      Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => w.__vis })
      Object.defineProperty(document, 'hidden', { configurable: true, get: () => w.__vis === 'hidden' })
      const raf = window.requestAnimationFrame.bind(window)
      w.__rafq = []
      window.requestAnimationFrame = (cb) => {
        if (w.__vis === 'hidden') { w.__rafq!.push(cb); return 0 }
        return raf(cb)
      }
    }
    w.__vis = h ? 'hidden' : 'visible'
    if (h) window.dispatchEvent(new Event('blur'))
    else for (const cb of w.__rafq!.splice(0)) window.requestAnimationFrame(cb)
    document.dispatchEvent(new Event('visibilitychange'))
    if (!h) window.dispatchEvent(new Event('focus'))
  }, hidden)
}

/**
 * Whether the grid on screen is what xterm would draw now: a screenshot as
 * drawn, then one after every terminal's rows are drawn again from a fresh
 * atlas (all of them: the atlas is shared, lib/termfont clearGlyphAtlas).
 */
async function paintIsCurrent(page: Page, id: string): Promise<boolean> {
  const grid = page.locator(`[data-term-session="${id}"] .xterm-screen`)
  // A blinking cursor would differ between any two shots.
  await page.evaluate((sid) => {
    const t = (window as unknown as Bench).__caprockBench.terms.get(sid) as { options: { cursorBlink: boolean } }
    t.options.cursorBlink = false
  }, id)
  await page.waitForTimeout(700)
  const before = await grid.screenshot()
  await page.evaluate(() => new Promise<void>((done) => {
    type T = { rows: number; refresh(a: number, b: number): void; clearTextureAtlas(): void }
    for (const t of (window as unknown as Bench).__caprockBench.terms.values() as Iterable<T>) {
      t.clearTextureAtlas()
      t.refresh(0, t.rows - 1)
    }
    requestAnimationFrame(() => requestAnimationFrame(() => done()))
  }))
  return before.equals(await grid.screenshot())
}

/** The WebGL context the terminal draws with, if any: alive, or gone. */
async function glState(page: Page, id: string): Promise<'none' | 'alive' | 'lost'> {
  return page.evaluate((sid) => {
    type T = { _core?: { _renderService?: { _renderer?: { value?: { _gl?: WebGL2RenderingContext } } } } }
    const gl = ((window as unknown as Bench).__caprockBench.terms.get(sid) as T | undefined)?._core?._renderService?._renderer?.value?._gl
    return !gl ? 'none' : gl.isContextLost() ? 'lost' : 'alive'
  }, id)
}

/** Takes the terminal's WebGL context away, as a GPU reset or a sleep does; `restoreAfterMs` gives it back. */
async function loseContext(page: Page, id: string, restoreAfterMs?: number): Promise<boolean> {
  return page.evaluate(([sid, ms]) => {
    for (const c of document.querySelectorAll<HTMLCanvasElement>(`[data-term-session="${sid}"] canvas`)) {
      const ext = c.getContext('webgl2')?.getExtension('WEBGL_lose_context')
      if (!ext) continue
      ext.loseContext()
      if (typeof ms === 'number') setTimeout(() => ext.restoreContext(), ms)
      return true
    }
    return false
  }, [id, restoreAfterMs] as const)
}

/** Whether this browser gives a page WebGL 2 at all (a CI runner without a GPU may not). */
async function hasWebgl(page: Page): Promise<boolean> {
  return page.evaluate(() => !!document.createElement('canvas').getContext('webgl2'))
}

type Own = { id: string; name: string }

/**
 * Runs body with sessions of this spec's own, named `e2e redraw <n>`, in
 * the stand's alpha project, and stops them after: the page first, so no
 * tab turns an ended agent into a shell, then the agents and any shell
 * that still appeared (fixtures.ts stopAgent).
 */
async function withOwn(app: App, page: Page, names: string[], body: (s: Own[]) => Promise<void>): Promise<void> {
  const url = app.stand.daemonURL
  const json = { 'Content-Type': 'application/json' }
  const shellsBefore = new Set(await shellIds(url))
  const started: Own[] = []
  try {
    for (const n of names) {
      const r = await fetch(`${url}/v1/agents`, { method: 'POST', headers: json, body: JSON.stringify({ cwd: app.session('alpha').cwd }) })
      const { session_id: id } = await r.json() as { session_id?: string }
      expect(r.ok && id, `start the session ${n}`).toBeTruthy()
      const s = { id: id!, name: `e2e redraw ${n}` }
      started.push(s)
      const nr = await fetch(`${url}/v1/sessions/${s.id}/name`, { method: 'PUT', headers: json, body: JSON.stringify({ name: s.name }) })
      expect(nr.ok, `name the session ${n}`).toBe(true)
    }
    await body(started)
  } finally {
    await page.close()
    for (const s of started) await stopAgent(url, s.id)
    for (const id of await shellIds(url)) if (!shellsBefore.has(id)) await stopAgent(url, id)
  }
}

/** A session's tab, in front, its terminal drawn. */
async function openTab(app: App, page: Page, s: Own) {
  await app.row(s.name).first().click()
  await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${s.name}`), selected: true })).toBeVisible()
  await expect.poll(() => app.termText(s.id)).not.toBe('')
  await expect(page.locator(`[data-term-session="${s.id}"] .xterm-screen`)).toBeVisible()
  return s
}

async function type(page: Page, line: string): Promise<void> {
  await page.getByRole('textbox', { name: 'Terminal input' }).first().focus()
  await page.keyboard.type(line)
  await page.keyboard.press('Enter')
}

test('the list is drawn once after the window was out of sight while it ran', async ({ app, page }) => {
  await withOwn(app, page, ['one'], async ([own]) => {
    await app.open()
    const s = await openTab(app, page, own!)
    const tag = await runAgents(page, 300)
    await page.waitForTimeout(1500)
    // Past PAGE_HIDDEN_SUSPEND_MS: the socket goes and resumes from its last byte.
    await setHidden(page, true)
    await page.waitForTimeout(5000)
    await setHidden(page, false)
    await waitDone(app, s.id, `agents-done 300 ${tag}`)
    await page.waitForTimeout(500)
    await dump(page, s.id, 'after')
    expect(await listRows(page, s.id, tag)).toEqual(lastFrame(300, tag))
    expect(await paintIsCurrent(page, s.id)).toBe(true)
  })
})

test('the list is drawn once after its tab was behind another while it ran', async ({ app, page }) => {
  await withOwn(app, page, ['one', 'two'], async ([own, other]) => {
    await app.open()
    const s = await openTab(app, page, own!)
    const tag = await runAgents(page, 300)
    await page.waitForTimeout(1500)
    // Past HIDDEN_HOLD_BYTES held: the socket goes and resumes when shown.
    await app.row(other!.name).first().click()
    await page.waitForTimeout(5000)
    await app.row(s.name).first().click()
    await waitDone(app, s.id, `agents-done 300 ${tag}`)
    await page.waitForTimeout(500)
    expect(await listRows(page, s.id, tag)).toEqual(lastFrame(300, tag))
    expect(await paintIsCurrent(page, s.id)).toBe(true)
  })
})

// Before: three seconds on a dead canvas after the event (the addon's wait
// for a restore), and for good without it.
for (const mode of ['told', 'silent'] as const) {
  test(`a lost WebGL context is replaced at once, never drawn on (${mode})`, async ({ app, page }) => {
    await withOwn(app, page, ['one'], async ([own]) => {
      await app.open()
      test.skip(!(await hasWebgl(page)), 'no WebGL 2 in this browser')
      const s = await openTab(app, page, own!)
      await dump(page, s.id, `${mode} before`)
      const tag = await runAgents(page, 200)
      await expect.poll(() => glState(page, s.id), { timeout: 8000 }).toBe('alive')
      if (mode === 'silent') {
        // WebKit can let a context go without telling the page: nothing on
        // the canvas hears the event.
        await page.evaluate(() => document.addEventListener('webglcontextlost', (e) => e.stopPropagation(), true))
      }
      expect(await loseContext(page, s.id)).toBe(true)
      // Off the lost context well inside the addon's own 3 s wait (before: still
      // on it then, and for good when the loss was silent).
      await expect.poll(() => glState(page, s.id), { timeout: 2000 }).not.toBe('lost')
      await page.evaluate(() => window.dispatchEvent(new Event('blur')))
      await page.evaluate(() => window.dispatchEvent(new Event('focus')))
      expect(await glState(page, s.id)).not.toBe('lost')
      await waitDone(app, s.id, `agents-done 200 ${tag}`)
      // A fresh context after the quiet wait.
      await expect.poll(() => glState(page, s.id), { timeout: 8000 }).toBe('alive')
      await dump(page, s.id, `${mode} after`)
      expect(await listRows(page, s.id, tag)).toEqual(lastFrame(200, tag))
      expect(await paintIsCurrent(page, s.id)).toBe(true)
    })
  })
}

// A context given back is not rebuilt in place: in WebKit that path deleted
// the old context's objects through the new one, a console error each.
test('a WebGL context given back after a loss leaves no errors and a current screen', async ({ app, page }) => {
  await withOwn(app, page, ['one'], async ([own]) => {
    await app.open()
    test.skip(!(await hasWebgl(page)), 'no WebGL 2 in this browser')
    const s = await openTab(app, page, own!)
    const tag = await runAgents(page, 200)
    await expect.poll(() => glState(page, s.id), { timeout: 8000 }).toBe('alive')
    expect(await loseContext(page, s.id, 500)).toBe(true)
    await waitDone(app, s.id, `agents-done 200 ${tag}`)
    await expect.poll(() => glState(page, s.id), { timeout: 8000 }).toBe('alive')
    expect(await listRows(page, s.id, tag)).toEqual(lastFrame(200, tag))
    expect(await paintIsCurrent(page, s.id)).toBe(true)
  })
})

test('the input box key hint goes when the window loses focus', async ({ app, page }) => {
  await withOwn(app, page, ['one'], async ([own]) => {
    await app.open()
    const s = await openTab(app, page, own!)
    await type(page, 'box')
    await app.waitTerm(s.id, '❯ type here')
    const at = await page.evaluate((sid) => {
      type Line = { translateToString(trim: boolean): string }
      type T = { rows: number; buffer: { active: { viewportY: number; getLine(i: number): Line | undefined } } }
      const t = (window as unknown as Bench).__caprockBench.terms.get(sid) as T
      let row = -1
      for (let i = 0; i < t.rows; i++) if (t.buffer.active.getLine(t.buffer.active.viewportY + i)?.translateToString(true).startsWith('❯ type here')) row = i
      const r = document.querySelector(`[data-term-session="${sid}"] .xterm-screen`)!.getBoundingClientRect()
      return { x: r.left + r.width / 2, y: r.top + (row + 0.5) * (r.height / t.rows) }
    }, s.id)
    await page.mouse.move(at.x, at.y)
    await expect(page.locator('[data-input-hint]')).toBeVisible()
    // Another app in front: the pointer leaves with the window, and no mouseleave comes.
    await page.evaluate(() => window.dispatchEvent(new Event('blur')))
    await expect(page.locator('[data-input-hint]')).toHaveCount(0)
  })
})
