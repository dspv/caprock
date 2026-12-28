/**
 * The chat view's acceptance (WP-14) as far as jsdom can show it: order from
 * the server through the live socket, each message once, the scrolling rule
 * while messages stream in and while an older page is revealed, and the open
 * time of a long session. jsdom does no layout, so every row of the log is
 * given a fixed height and the log a real scrollTop — the hook only reads
 * geometry, so this is the arithmetic a browser would hand it. The pixel
 * measurements in a real browser are in the PR.
 */
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest'
import type { Event } from '@/lib/api'
import { live } from '@/lib/live'
import { shell } from '@/lib/shell'
import { DROP_PATHS_EVENT, DROP_ZONE_ATTR } from '@/lib/xtermInput'
import * as remoteDrop from '@/lib/remoteDrop'
import type { LinkPhase } from '@/lib/reconnect'
import { ChatView, CHAT_GAP_PAGES, CHAT_HELD_MAX, CHAT_PAGE_EVENTS, CHAT_WINDOW, CLEARED_DIVIDER } from './ChatView'
import { resetPickerCache } from './ChatPicker'

const store = vi.hoisted(() => ({
  events: [] as Event[], inputs: [] as string[], before: 0, prompt: false, busy: false,
  queued: [] as { id: number; session_id: string; text: string; created_at: number; updated_at: number }[],
  calls: [] as string[],
  undelivered: [] as { id: number; session_id: string; text: string; created_at: number; updated_at: number; undelivered_at?: number }[],
  resendTo: 's',
  // A question the queue waits on, what the card answered, and the
  // daemon's refusal when it has one (POST /v1/agents/{id}/answer).
  asking: false,
  answers: [] as string[],
  answerErr: null as null | { status: number; error: string },
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  const order = (a: Event, b: Event) => Date.parse(a.ts) - Date.parse(b.ts) || a.id - b.id
  return {
    ...actual,
    api: {
      ...actual.api,
      recentEvents: async (_id: string, limit: number) => store.events.slice().sort(order).slice(-limit),
      eventsBefore: async (_id: string, before: number, limit: number) => {
        store.before++
        const all = store.events.slice().sort(order)
        const at = all.findIndex((e) => e.id === before)
        return all.slice(Math.max(0, at - limit), at)
      },
      agentInput: async (_id: string, data: string) => { store.inputs.push(data) },
      // The daemon types each path as the desktop terminal does (xtermInput
      // pathInput), in a session that asked for bracketed paste.
      agentPaths: async (_id: string, paths: readonly string[]) => {
        const { pathInput } = await import('@/lib/xtermInput')
        for (const p of paths) store.inputs.push(pathInput(p, true))
      },
      permission: async () => ({ permission: store.prompt ? { id: 'p', tool: 'Bash', detail: 'ls', since: '' } : null }),
      // The daemon's allow-list (internal/api/paste.go): an .exe is refused.
      paste: async (f: { name: string }) => {
        if (f.name.endsWith('.exe')) throw new actual.ApiError(415, 'Unsupported Media Type', { error: 'unsupported file type: .exe', detail: 'accepted: images (png); PDF (pdf)' })
        return { path: `/data/paste/${f.name}` }
      },
      // The daemon's queue (ADR-053): typed at once at the prompt, held mid-turn
      // or while a prompt waits.
      queue: async (id: string) => view(id),
      queueSend: async (id: string, text: string) => {
        if (!store.busy && !store.prompt && store.queued.length === 0) {
          store.inputs.push(text, '\r')
          return { sent: true, queue: view(id) }
        }
        const m = { id: store.queued.length + 100, session_id: id, text, created_at: 0, updated_at: 0 }
        store.queued.push(m)
        return { sent: false, queued: m, queue: view(id) }
      },
      queueEdit: async (id: string, qid: number, text: string) => {
        store.calls.push(`edit ${qid} ${text}`)
        store.queued = store.queued.map((m) => (m.id === qid ? { ...m, text } : m))
        return view(id)
      },
      queueCancel: async (id: string, qid: number) => {
        store.calls.push(`cancel ${qid}`)
        store.queued = store.queued.filter((m) => m.id !== qid)
        store.undelivered = store.undelivered.filter((m) => m.id !== qid)
        return view(id)
      },
      queueResend: async (id: string, ids?: readonly number[]) => {
        store.calls.push(`resend ${ids?.join(',') ?? 'all'}`)
        store.undelivered = ids ? store.undelivered.filter((m) => !ids.includes(m.id)) : []
        return { session_id: store.resendTo, resumed: store.resendTo === id, started: true, queue: view(id) }
      },
      queueSendNow: async (id: string, qid: number) => {
        store.calls.push(`now ${qid}`)
        const m = store.queued.find((x) => x.id === qid)
        store.queued = store.queued.filter((x) => x.id !== qid)
        if (m) store.inputs.push(m.text, '\r')
        return view(id)
      },
      answerQuestion: async (_id: string, a: { option: number } | { text: string }) => {
        if (store.answerErr) throw new actual.ApiError(store.answerErr.status, 'refused', { error: store.answerErr.error })
        store.answers.push('option' in a ? `option ${a.option}` : `text ${a.text}`)
      },
      sessionCommands: async () => ({ agent: 'claude', commands: [
        { name: 'clear', description: 'Clear the conversation', source: 'builtin' },
        { name: 'compact', description: 'Compact the conversation', source: 'builtin' },
        { name: 'ship', description: 'Ship it', source: 'project' },
      ] }),
      sessionFiles: async () => ({ files: ['README.md', 'src/main.go', 'src/queue.go', 'ui/src/App.tsx'] }),
    },
  }
})

function view(id: string) {
  return { session_id: id, messages: store.queued.slice(), waiting: store.prompt ? 'permission' : store.asking ? 'question' : store.busy ? 'turn' : '', undelivered: store.undelivered.slice() }
}

const BASE = Date.UTC(2026, 9, 5, 12, 0, 0)
const ROW = 20
const VIEW = 400

function msg(id: number, text = `message ${id}`): Event {
  return { id, ts: new Date(BASE + id * 1000).toISOString(), session_id: 's', source: 'hook', kind: 'turn.user', payload: { prompt: text } }
}

function shuffle<T>(xs: T[], seed = 11): T[] {
  const out = xs.slice()
  let s = seed
  for (let i = out.length - 1; i > 0; i--) {
    s = (s * 1103515245 + 12345) % 2 ** 31
    const j = s % (i + 1)
    ;[out[i], out[j]] = [out[j]!, out[i]!]
  }
  return out
}

const scrollTops = new WeakMap<Element, number>()
const isLog = (el: Element) => el.getAttribute('role') === 'log'
/** What CSS would give a row: none for one styled `h-0`, a fixed height otherwise. */
const heightOf = (el: Element) => (el.classList.contains('h-0') ? 0 : ROW)
const contentHeight = (el: Element) => Array.from(el.children).reduce((y, c) => y + heightOf(c), 0)
const realRect = Element.prototype.getBoundingClientRect
const GEOMETRY = ['clientHeight', 'scrollHeight', 'scrollTop'] as const
const originals = GEOMETRY.map((k) => Object.getOwnPropertyDescriptor(HTMLElement.prototype, k))

// The live store must not open a socket of its own here. It did: the first
// render subscribed, jsdom dialled ws://localhost:3000/v1/live, nothing
// answered, and the close set the phase to "reconnecting" whenever it landed —
// mid-test on a busy machine, after beforeEach had set it live. A message
// sent in that window was held as "Will send when connected" instead of
// reaching the queue (CI run 38753475630). Each test sets the phase itself
// (setPhase) and delivers frames by hand (live.handle).
vi.spyOn(live, 'start').mockImplementation(() => {})

/** The live socket's state, as the reconnect policy would set it. */
function setPhase(phase: LinkPhase) {
  act(() => { (live as unknown as { set: (p: object) => void }).set({ link: { phase, attempt: 0, nextAt: null, downSince: null } }) })
}

beforeEach(() => {
  store.events = []
  store.inputs = []
  store.before = 0
  store.prompt = false
  store.busy = false
  store.queued = []
  store.calls = []
  store.undelivered = []
  store.resendTo = 's'
  store.asking = false
  store.answers = []
  store.answerErr = null
  resetPickerCache()
  sessionStorage.clear()
  setPhase('live')
  Object.defineProperty(HTMLElement.prototype, 'clientHeight', { configurable: true, get(this: Element) { return isLog(this) ? VIEW : 0 } })
  Object.defineProperty(HTMLElement.prototype, 'scrollHeight', { configurable: true, get(this: Element) { return isLog(this) ? contentHeight(this) : 0 } })
  Object.defineProperty(HTMLElement.prototype, 'scrollTop', {
    configurable: true,
    get(this: Element) { return scrollTops.get(this) ?? 0 },
    set(this: Element, v: number) {
      const max = Math.max(0, contentHeight(this) - VIEW)
      scrollTops.set(this, Math.max(0, Math.min(v, max)))
    },
  })
  Element.prototype.getBoundingClientRect = function (this: Element) {
    const parent = this.parentElement
    if (parent && isLog(parent)) {
      const before = Array.from(parent.children).slice(0, Array.from(parent.children).indexOf(this))
      const top = before.reduce((y, c) => y + heightOf(c), 0) - parent.scrollTop
      const h = heightOf(this)
      return { top, bottom: top + h, height: h, left: 0, right: 100, width: 100, x: 0, y: top, toJSON: () => ({}) } as DOMRect
    }
    return { top: 0, bottom: VIEW, height: VIEW, left: 0, right: 100, width: 100, x: 0, y: 0, toJSON: () => ({}) } as DOMRect
  }
})

afterEach(() => {
  GEOMETRY.forEach((k, i) => {
    const d = originals[i]
    if (d) Object.defineProperty(HTMLElement.prototype, k, d)
    else delete (HTMLElement.prototype as unknown as Record<string, unknown>)[k]
  })
  Element.prototype.getBoundingClientRect = realRect
})

const log = () => screen.getByRole('log')
const renderedIds = () => Array.from(log().querySelectorAll('[data-msg-id]')).map((el) => Number(el.getAttribute('data-msg-id')))

function firstVisible(): { id: string; top: number } {
  for (const c of Array.from(log().children)) {
    const r = c.getBoundingClientRect()
    if (r.bottom > 0 && c.hasAttribute('data-msg-id')) return { id: c.getAttribute('data-msg-id')!, top: r.top }
  }
  throw new Error('nothing visible')
}

async function deliver(events: Event[]) {
  await act(async () => {
    for (const e of events) live.handle({ type: 'event', data: e })
    await new Promise((r) => setTimeout(r, 40))
  })
}

describe('ChatView', () => {
  it('50 messages out of order and 10 duplicates over the live socket: rendered in server order, each once', async () => {
    render(<ChatView sessionId="s" canType={false} />)
    await screen.findByText('No messages yet')
    const server = Array.from({ length: 50 }, (_, i) => msg(i + 1, `μήνυμα ${i + 1} 日本 🙂`))
    const dupes = shuffle(server, 5).slice(0, 10)
    // Delivered in separate bursts, so later frames land among earlier ones.
    const delivery = shuffle([...server, ...dupes])
    for (let i = 0; i < delivery.length; i += 7) await deliver(delivery.slice(i, i + 7))
    expect(renderedIds()).toEqual(server.map((e) => e.id))
    expect(new Set(renderedIds()).size).toBe(50)
    expect(screen.getByText('μήνυμα 1 日本 🙂')).toBeInTheDocument()
  })

  it('a "continue" Caprock typed after an API error says so under it (ADR-105)', async () => {
    store.events = [
      { ...msg(1, 'continue'), payload: { prompt: 'continue', via: 'auto_resume' } },
      msg(2, 'mine'),
    ]
    render(<ChatView sessionId="s" canType={false} />)
    await screen.findByText('mine')
    const marks = log().querySelectorAll('[data-via="auto_resume"]')
    expect(marks).toHaveLength(1)
    expect(marks[0]).toHaveTextContent('sent by Caprock after an API error')
  })

  it('an event replayed after it was fetched, and a late one older than what is shown, land in place', async () => {
    store.events = [1, 2, 3, 5, 6].map((i) => msg(i))
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toEqual([1, 2, 3, 5, 6]))
    await deliver([msg(6), msg(2), msg(4)])
    expect(renderedIds()).toEqual([1, 2, 3, 4, 5, 6])
  })

  it('a reset from the live socket refetches, and what was missed lands in place once', async () => {
    store.events = [1, 2].map((i) => msg(i))
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toEqual([1, 2]))
    store.events = [1, 2, 3, 4].map((i) => msg(i))
    await act(async () => { live.handle({ type: 'reset', data: { seq: 1 } }); await new Promise((r) => setTimeout(r, 20)) })
    await waitFor(() => expect(renderedIds()).toEqual([1, 2, 3, 4]))
    await deliver([msg(3), msg(4)])
    expect(renderedIds()).toEqual([1, 2, 3, 4])
  })

  it('200 messages streamed while scrolled up: the first visible message stays put, and the pill counts them', async () => {
    store.events = Array.from({ length: 100 }, (_, i) => msg(i + 1))
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toHaveLength(100))
    const el = log()
    expect(el.scrollTop).toBe(el.scrollHeight - VIEW)
    act(() => { el.scrollTop = 1000; fireEvent.scroll(el) })
    const before = firstVisible()
    for (let i = 0; i < 200; i += 20) await deliver(Array.from({ length: 20 }, (_, k) => msg(1000 + i + k)))
    const after = firstVisible()
    expect(after.id).toBe(before.id)
    expect(Math.abs(after.top - before.top)).toBeLessThanOrEqual(1)
    expect(screen.getByRole('button', { name: /200/ })).toBeInTheDocument()
  })

  it('at the bottom it follows', async () => {
    store.events = Array.from({ length: 50 }, (_, i) => msg(i + 1))
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toHaveLength(50))
    await deliver([msg(500)])
    const el = log()
    expect(el.scrollHeight - el.scrollTop - VIEW).toBeLessThanOrEqual(4)
    expect(screen.queryByRole('button', { name: /new/ })).toBeNull()
  })

  it('following a busy agent for hours holds at most CHAT_HELD_MAX messages; scrolling back pages the rest in', async () => {
    store.events = Array.from({ length: 50 }, (_, i) => msg(i + 1))
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toHaveLength(50))
    const total = 50 + CHAT_HELD_MAX * 3
    for (let i = 51; i <= total; i += 90) {
      const batch = Array.from({ length: Math.min(90, total - i + 1) }, (_, k) => msg(i + k))
      store.events.push(...batch)
      await deliver(batch)
      expect(renderedIds().length).toBeLessThanOrEqual(CHAT_HELD_MAX)
    }
    expect(renderedIds()[renderedIds().length - 1]).toBe(total)
    const el = log()
    expect(el.scrollHeight - el.scrollTop - VIEW).toBeLessThanOrEqual(4)
    // What was let go comes back from the daemon, in place.
    const kept = renderedIds()[0]!
    el.scrollTop = 10
    await act(async () => { fireEvent.scroll(el); await new Promise((r) => setTimeout(r, 40)) })
    await waitFor(() => expect(renderedIds()[0]).toBeLessThan(kept))
    expect(store.before).toBeGreaterThan(0)
  }, 20_000)

  it('an older page revealed at the top keeps the first visible message in place', async () => {
    store.events = Array.from({ length: CHAT_PAGE_EVENTS * 2 }, (_, i) => msg(i + 1))
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toHaveLength(CHAT_WINDOW))
    const el = log()
    // Near the top, the first message partly visible: what a reader sees
    // when the next page is revealed.
    el.scrollTop = 10
    const first = firstVisible()
    act(() => { fireEvent.scroll(el) })
    await waitFor(() => expect(renderedIds().length).toBeGreaterThan(CHAT_WINDOW))
    expect(firstVisible()).toEqual(first)
    // Revealing again past what was fetched asks the daemon for the page before.
    for (let i = 0; i < 6; i++) {
      el.scrollTop = 10
      const before = firstVisible()
      await act(async () => { fireEvent.scroll(el); await new Promise((r) => setTimeout(r, 20)) })
      const after = firstVisible()
      expect(after.id).toBe(before.id)
      expect(Math.abs(after.top - before.top)).toBeLessThanOrEqual(1)
    }
    await waitFor(() => expect(renderedIds()[0]).toBe(1))
    expect(screen.getByText('start of session')).toBeInTheDocument()
  })

  it('a 2,000-message session opens on its newest window: never more rows drawn, no older page read', async () => {
    store.events = Array.from({ length: 2000 }, (_, i) => msg(i + 1))
    // What keeps the open fast is what it does not do: draw the 2,000 rows
    // or read pages back. A 500 ms wall-clock bound measured the runner
    // (1,215 ms on a loaded machine) and passed a slow open on a fast one;
    // the most rows ever in the log, and the pages asked for, do neither.
    let peak = 0
    const seen = new MutationObserver(() => { peak = Math.max(peak, document.querySelectorAll('[data-msg-id]').length) })
    seen.observe(document.body, { childList: true, subtree: true })
    try {
      render(<ChatView sessionId="s" canType={false} />)
      await waitFor(() => expect(renderedIds()).toHaveLength(CHAT_WINDOW))
      await act(async () => { await new Promise((r) => setTimeout(r, 40)) })
    } finally {
      seen.disconnect()
    }
    expect(renderedIds()).toEqual(Array.from({ length: CHAT_WINDOW }, (_, i) => 2000 - CHAT_WINDOW + 1 + i))
    expect(peak).toBe(CHAT_WINDOW)
    expect(store.before).toBe(0)
  })

  it('types into the session: the text, then Enter, in that order', async () => {
    render(<ChatView sessionId="s" canType />)
    const field = screen.getByLabelText('Type to the session')
    fireEvent.change(field, { target: { value: 'καλημέρα' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(store.inputs).toEqual(['καλημέρα', '\r']), { timeout: 1000 })
  })

  it('a reconnect whose newest page misses what is held pages back to it: nothing lost, the reader stays put', async () => {
    store.events = Array.from({ length: CHAT_PAGE_EVENTS }, (_, i) => msg(i + 1))
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toHaveLength(CHAT_WINDOW))
    const el = log()
    act(() => { el.scrollTop = 1000; fireEvent.scroll(el) })
    const before = firstVisible()
    const shownFirst = renderedIds()[0]!
    // 1,200 events arrived while away, more than one page past what is held.
    const total = CHAT_PAGE_EVENTS * 5
    store.events = Array.from({ length: total }, (_, i) => msg(i + 1))
    store.before = 0
    await act(async () => { live.handle({ type: 'reset', data: { seq: 1 } }); await new Promise((r) => setTimeout(r, 40)) })
    await waitFor(() => expect(renderedIds()[renderedIds().length - 1]).toBe(total))
    const ids = renderedIds()
    expect(ids[0]).toBe(shownFirst)
    expect(ids).toEqual(Array.from({ length: total - shownFirst + 1 }, (_, i) => shownFirst + i))
    expect(store.before).toBe(4)
    const after = firstVisible()
    expect(after.id).toBe(before.id)
    expect(Math.abs(after.top - before.top)).toBeLessThanOrEqual(1)
    // 1,200 new, which the pill caps at 999+.
    expect(screen.getByRole('button', { name: /999\+/ })).toBeInTheDocument()
  })

  it('a hole wider than the pages it may fetch starts again from the newest page', async () => {
    store.events = Array.from({ length: CHAT_PAGE_EVENTS }, (_, i) => msg(i + 1))
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toHaveLength(CHAT_WINDOW))
    const total = CHAT_PAGE_EVENTS * (CHAT_GAP_PAGES + 3)
    store.events = Array.from({ length: total }, (_, i) => msg(i + 1))
    store.before = 0
    await act(async () => { live.handle({ type: 'reset', data: { seq: 1 } }); await new Promise((r) => setTimeout(r, 40)) })
    await waitFor(() => expect(renderedIds()[0]).toBe(total - CHAT_WINDOW + 1))
    expect(store.before).toBe(CHAT_GAP_PAGES)
    expect(renderedIds()).toHaveLength(CHAT_WINDOW)
  })

  it('a short conversation sits at the bottom, next to the field', async () => {
    store.events = [msg(1), msg(2)]
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toEqual([1, 2]))
    // The flex column and the first row's auto top margin are what push it
    // down in a browser; the measurements at 390, 320 and 1400 px are in the PR.
    expect(log().className).toMatch(/\bflex-col\b/)
    expect(log().firstElementChild!.className).toMatch(/\bmt-auto\b/)
  })

  it('a call its turn cut off says "interrupted"; only the current one says "running"', async () => {
    const call = (id: number, use: string): Event => ({ ...msg(id), source: 'codex' as Event['source'], kind: 'tool.pre', tool: 'exec', payload: { tool_name: 'exec', tool_use_id: use, tool_input: { command: 'await tools.exec_command({cmd:"sleep 60"})' } } })
    store.events = [
      call(1, 'a'),
      { ...msg(2), source: 'codex' as Event['source'], kind: 'tool.post', tool: 'exec', payload: { tool_use_id: 'a', tool_response: '', interrupted: true } },
      msg(3, 'try again'),
      call(4, 'b'),
    ]
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toEqual([1, 3, 4]))
    const line = (id: number) => log().querySelector(`[data-msg-id="${id}"]`)!.textContent
    expect(line(1)).toBe('exec  sleep 60interrupted')
    expect(line(4)).toBe('exec  sleep 60running')
  })

  // The app's Chat view of a tab (owner, 2026-10-20): a call in plain words,
  // the raw call behind it when opened.
  it('in the app, a tool call reads in plain words, and opens to the call as it was', async () => {
    const pre = (id: number, tool: string, input: object, use: string): Event => ({ ...msg(id), kind: 'tool.pre', tool, payload: { tool_name: tool, tool_use_id: use, tool_input: input } })
    store.events = [
      msg(1, 'Which GPU?'),
      pre(2, 'WebSearch', { query: 'rtx 3060 ti local llm' }, 'a'),
      { ...msg(3), kind: 'tool.post', tool: 'WebSearch', payload: { tool_use_id: 'a', tool_response: '3 results' } },
      pre(4, 'Bash', { command: 'nvidia-smi' }, 'b'),
    ]
    render(<ChatView sessionId="s" canType={false} desk />)
    // Two calls in a row are one line saying what they did; a click opens them.
    const steps = await waitFor(() => { const el = log().querySelector('[data-steps]'); expect(el).toBeTruthy(); return el! })
    expect(renderedIds()).toEqual([1])
    expect(steps.textContent).toBe('2 steps · searched the web, ran a commandrunning')
    fireEvent.click(steps.querySelector('button')!)
    expect(renderedIds()).toEqual([1, 2, 4])
    const line = (id: number) => log().querySelector(`[data-msg-id="${id}"]`)!
    expect(line(2).textContent).toBe('Searched the web: rtx 3060 ti local llm')
    expect(line(4).textContent).toBe('Ran nvidia-smirunning')
    fireEvent.click(line(2).querySelector('button')!)
    expect(line(2).textContent).toContain('"query": "rtx 3060 ti local llm"')
  })

  it('a question with options says what is asked, and Open in Terminal is the way to answer it', async () => {
    store.events = [
      msg(1, 'Plan it'),
      { ...msg(2), kind: 'tool.pre', tool: 'AskUserQuestion', payload: { tool_name: 'AskUserQuestion', tool_use_id: 'q', tool_input: { questions: [{ question: 'Which database?', options: [{ label: 'SQLite' }, { label: 'Postgres' }] }] } } },
    ]
    const open = vi.fn()
    render(<ChatView sessionId="s" canType={false} desk onOpenTerminal={open} />)
    const q = await waitFor(() => { const el = log().querySelector('[data-chat-question]'); expect(el).toBeTruthy(); return el! })
    expect(q.textContent).toContain('Which database?')
    expect(q.textContent).toContain('SQLite · Postgres')
    fireEvent.click(screen.getByRole('button', { name: 'Open in Terminal' }))
    expect(open).toHaveBeenCalledTimes(1)
    expect(store.inputs).toEqual([])
    // Answered: the line goes.
    await deliver([{ ...msg(3), kind: 'tool.post', tool: 'AskUserQuestion', payload: { tool_use_id: 'q', tool_response: 'SQLite' } }])
    expect(log().querySelector('[data-chat-question]')).toBeNull()
  })

  const asked = (questions: unknown[]): Event => ({ ...msg(2), kind: 'tool.pre', tool: 'AskUserQuestion', payload: { tool_name: 'AskUserQuestion', tool_use_id: 'q', tool_input: { questions } } })
  const dbQuestion = { question: 'Which database?', options: [{ label: 'SQLite' }, { label: 'Postgres (Recommended)' }] }
  const card = () => waitFor(() => { const el = log().querySelector('[data-chat-question]'); expect(el).toBeTruthy(); return el as HTMLElement })

  it('a single question in a session the chat types into is answered with a tap', async () => {
    store.events = [msg(1, 'Plan it'), asked([dbQuestion])]
    render(<ChatView sessionId="s" canType agent="claude" phone />)
    const q = await card()
    const pg = within(q).getByRole('button', { name: /^Postgres.*Recommended$/ })
    expect(pg.className).toContain('min-h-[44px]')
    fireEvent.click(pg)
    await waitFor(() => expect(q.querySelector('[data-question-chosen]')?.textContent).toBe('Answered: Postgres'))
    expect(store.answers).toEqual(['option 1'])
    // Nothing went in as keys: the daemon presses the option.
    expect(store.inputs).toEqual([])
  })

  it('Other… answers in words', async () => {
    store.events = [msg(1, 'Plan it'), asked([dbQuestion])]
    render(<ChatView sessionId="s" canType agent="claude" phone />)
    const q = await card()
    fireEvent.click(within(q).getByRole('button', { name: 'Other…' }))
    fireEvent.change(within(q).getByLabelText('Your answer'), { target: { value: 'MySQL' } })
    fireEvent.click(within(q).getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(store.answers).toEqual(['text MySQL']))
    await waitFor(() => expect(q.textContent).toContain('Answered: MySQL'))
  })

  it('a refusal says why in one line and keeps Open in Terminal', async () => {
    store.events = [msg(1, 'Plan it'), asked([dbQuestion])]
    store.answerErr = { status: 409, error: 'that question is no longer on the screen' }
    const open = vi.fn()
    render(<ChatView sessionId="s" canType agent="claude" onOpenTerminal={open} />)
    const q = await card()
    fireEvent.click(within(q).getByRole('button', { name: 'SQLite' }))
    await waitFor(() => expect(q.textContent).toContain('Not answered: that question is no longer on the screen'))
    fireEvent.click(within(q).getByRole('button', { name: 'Open in Terminal' }))
    expect(open).toHaveBeenCalledTimes(1)
  })

  it('several questions, a multi-select, another agent or a watch-only device stay read-only', async () => {
    for (const [questions, props] of [
      [[dbQuestion, { question: 'Which port?', options: [{ label: '5432' }] }], { canType: true, agent: 'claude' }],
      [[{ ...dbQuestion, multiSelect: true }], { canType: true, agent: 'claude' }],
      [[dbQuestion], { canType: true, agent: 'codex' }],
      [[dbQuestion], { canType: false, agent: 'claude' }],
    ] as const) {
      store.events = [msg(1, 'Plan it'), asked([...questions])]
      const r = render(<ChatView sessionId="s" {...props} />)
      const q = await card()
      expect(q.textContent).toContain('Answered in the terminal')
      expect(within(q).queryByRole('button', { name: 'SQLite' })).toBeNull()
      r.unmount()
    }
  })

  it('a message queued behind the question can be sent as its answer', async () => {
    store.events = [msg(1, 'Plan it'), asked([dbQuestion])]
    store.asking = true
    store.queued = [{ id: 100, session_id: 's', text: 'Use MySQL', created_at: 0, updated_at: 0 }]
    render(<ChatView sessionId="s" canType agent="claude" />)
    const bubble = await waitFor(() => { const el = log().querySelector('[data-queued-id="100"]'); expect(el).toBeTruthy(); return el as HTMLElement })
    expect(bubble.textContent).not.toContain('answer it in the terminal')
    fireEvent.click(within(bubble).getByRole('button', { name: 'Send as answer' }))
    await waitFor(() => expect(store.answers).toEqual(['text Use MySQL']))
    await waitFor(() => expect(store.calls).toEqual(['cancel 100']))
    await waitFor(() => expect(log().querySelector('[data-queued-id="100"]')).toBeNull())
  })

  it('offline, a message is held as "will send", and goes when the live socket is back', async () => {
    render(<ChatView sessionId="s" canType />)
    setPhase('reconnecting')
    fireEvent.change(screen.getByLabelText('Type to the session'), { target: { value: 'ciao' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    expect(screen.getByText('Will send when connected')).toBeInTheDocument()
    await new Promise((r) => setTimeout(r, 150))
    expect(store.inputs).toEqual([])
    act(() => { live.handle({ type: 'hello', data: { server_time: Date.now() } }) })
    await waitFor(() => expect(store.inputs).toEqual(['ciao', '\r']), { timeout: 1000 })
    expect(screen.queryByText('Will send when connected')).toBeNull()
  })

  it('offline, a raw key is refused, never queued', () => {
    // The key row open, as on a touch screen; under a mouse it is folded behind Keys.
    render(<ChatView sessionId="s" canType foldKeys={false} />)
    setPhase('reconnecting')
    fireEvent.click(screen.getByRole('button', { name: /^Escape/ }))
    expect(screen.getByText(/Esc was not sent/)).toBeInTheDocument()
    expect(store.inputs).toEqual([])
  })

  it('under a mouse the raw keys are folded behind Keys, never a row of touch keys (owner, 2026-11-28)', () => {
    render(<ChatView sessionId="s" canType />)
    expect(screen.queryByRole('group', { name: 'Keys' })).toBeNull()
    expect(screen.queryByRole('button', { name: /^Escape/ })).toBeNull()
  })

  it('back with a permission prompt waiting, the held message goes to the queue, never into the prompt', async () => {
    store.prompt = true
    render(<ChatView sessionId="s" canType />)
    setPhase('reconnecting')
    fireEvent.change(screen.getByLabelText('Type to the session'), { target: { value: 'yes do it' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    act(() => { live.handle({ type: 'hello', data: { server_time: Date.now() } }) })
    expect(await screen.findByText(/a permission prompt is on the screen; answer it first/)).toBeInTheDocument()
    expect(screen.getByText('yes do it')).toBeInTheDocument()
    // Send now is not offered while the prompt is on the screen.
    expect(screen.queryByRole('button', { name: 'Send now' })).toBeNull()
    expect(store.inputs).toEqual([])
  })

  it('mid-turn, a message is queued as a bubble; edit, cancel and send now reach the daemon', async () => {
    store.busy = true
    render(<ChatView sessionId="s" canType />)
    const field = screen.getByLabelText('Type to the session')
    for (const text of ['first', 'second']) {
      fireEvent.change(field, { target: { value: text } })
      fireEvent.click(screen.getByRole('button', { name: 'Send' }))
      await screen.findByText(text)
    }
    expect(store.inputs).toEqual([])
    // No choice is asked: a plain outgoing bubble with a muted status line.
    // Waited for: the count is there only once the daemon answered for both.
    expect(await screen.findByText('Queued — goes in after the current turn · 1 of 2')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Edit the queued message: first' }))
    fireEvent.change(screen.getByLabelText('Edit the queued message'), { target: { value: 'first, better' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await screen.findByText('first, better')
    fireEvent.click(screen.getByRole('button', { name: 'Cancel the queued message: second' }))
    await waitFor(() => expect(screen.queryByText('second')).toBeNull())
    fireEvent.click(screen.getByRole('button', { name: 'Send now' }))
    await waitFor(() => expect(store.inputs).toEqual(['first, better', '\r']))
    expect(store.calls).toEqual(['edit 100 first, better', 'cancel 101', 'now 100'])
    await waitFor(() => expect(screen.queryByText(/^Sends when Claude/)).toBeNull())
  })

  it('the queue follows the live socket: a frame from the other device redraws it', async () => {
    render(<ChatView sessionId="s" canType />)
    // The first read of the queue lands first; the frames come after it.
    await act(async () => { await new Promise((r) => setTimeout(r, 20)) })
    act(() => {
      live.handle({ type: 'queue', data: { session_id: 's', waiting: 'turn', messages: [{ id: 7, session_id: 's', text: 'from the phone', created_at: 0, updated_at: 0 }] } })
    })
    expect(await screen.findByText('from the phone')).toBeInTheDocument()
    act(() => { live.handle({ type: 'queue', data: { session_id: 'other', waiting: '', messages: [] } }) })
    expect(screen.getByText('from the phone')).toBeInTheDocument()
    act(() => { live.handle({ type: 'queue', data: { session_id: 's', waiting: '', messages: [] } }) })
    await waitFor(() => expect(screen.queryByText('from the phone')).toBeNull())
  })

  it('/ at the start lists the commands; ↓ and Enter put one in the field, nothing is sent', async () => {
    render(<ChatView sessionId="s" canType />)
    const field = screen.getByLabelText('Type to the session') as HTMLTextAreaElement
    fireEvent.change(field, { target: { value: '/c', selectionStart: 2, selectionEnd: 2 } })
    expect(await screen.findByRole('option', { name: /\/clear/ })).toBeInTheDocument()
    expect(screen.queryByRole('option', { name: /\/ship/ })).toBeNull()
    fireEvent.keyDown(field, { key: 'ArrowDown' })
    fireEvent.keyDown(field, { key: 'Enter' })
    expect(field.value).toBe('/compact ')
    expect(screen.queryByRole('listbox')).toBeNull()
    expect(store.inputs).toEqual([])
  })

  it('@ lists the folder\'s files, fuzzy; a tap inserts the path; Esc closes without changing the text', async () => {
    render(<ChatView sessionId="s" canType />)
    const field = screen.getByLabelText('Type to the session') as HTMLTextAreaElement
    fireEvent.change(field, { target: { value: 'look at @qu', selectionStart: 11, selectionEnd: 11 } })
    const opt = await screen.findByRole('option', { name: /queue\.go/ })
    fireEvent.click(opt)
    expect(field.value).toBe('look at @src/queue.go ')
    fireEvent.change(field, { target: { value: 'mail me@x and @', selectionStart: 15, selectionEnd: 15 } })
    expect(await screen.findByRole('listbox', { name: 'Files' })).toBeInTheDocument()
    fireEvent.keyDown(field, { key: 'Escape' })
    expect(screen.queryByRole('listbox')).toBeNull()
    expect(field.value).toBe('mail me@x and @')
  })

  it('the session ending while a message waits turns it into a draft, still on screen', () => {
    const { rerender } = render(<ChatView sessionId="s" canType />)
    setPhase('reconnecting')
    fireEvent.change(screen.getByLabelText('Type to the session'), { target: { value: 'one more' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    rerender(<ChatView sessionId="s" canType={false} ended />)
    expect(screen.getByText('Not sent — the session ended')).toBeInTheDocument()
    expect(store.inputs).toEqual([])
  })

  it('an ended session opened afresh has no input', () => {
    render(<ChatView sessionId="s" canType={false} ended />)
    expect(screen.queryByLabelText('Type to the session')).toBeNull()
  })

  it('a photo is saved by the daemon, shown as a chip, and pasted before the words as the desktop terminal pastes it', async () => {
    render(<ChatView sessionId="s" canType />)
    const field = screen.getByLabelText('Type to the session') as HTMLTextAreaElement
    fireEvent.change(screen.getByTestId('photo-picker'), { target: { files: [new File(['x'], 'IMG_0001.png', { type: 'image/png' })] } })
    expect(await screen.findByRole('button', { name: 'Remove Image 1' })).toBeInTheDocument()
    expect(field.value).toBe('')
    expect(store.inputs).toEqual([])
    fireEvent.change(field, { target: { value: 'what is wrong here?' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    // The paste the desktop terminal writes for a dropped image, then the words and Enter.
    await waitFor(() => expect(store.inputs).toEqual(['\x1b[200~ "/data/paste/IMG_0001.png"\x1b[201~', 'what is wrong here?', '\r']), { timeout: 1000 })
  })

  // Owner, 2026-10-23: a Markdown file from the phone, typed in by its path
  // as the desktop types a dropped one (no bracketed paste: not an image).
  it('a document is saved, shown by its name, and typed in by its path before the words', async () => {
    render(<ChatView sessionId="s" canType />)
    fireEvent.change(screen.getByTestId('photo-picker'), { target: { files: [new File(['# plan'], 'plan.md')] } })
    expect(await screen.findByRole('button', { name: 'Remove plan.md' })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Type to the session'), { target: { value: 'follow it' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(store.inputs).toEqual(['"/data/paste/plan.md" ', 'follow it', '\r']), { timeout: 1000 })
  })

  it('a file the daemon refuses is not attached, and its reason shows under the field', async () => {
    render(<ChatView sessionId="s" canType />)
    fireEvent.change(screen.getByTestId('photo-picker'), { target: { files: [new File(['x'], 'setup.exe')] } })
    expect((await screen.findByRole('alert')).textContent).toBe("setup.exe can't be attached: .exe isn't a supported type. Photos, PDFs, text, Markdown, office, data and source files can.")
    expect(screen.queryByRole('list', { name: 'Attachments' })).toBeNull()
  })

  it('a viewer gets no input', async () => {
    render(<ChatView sessionId="s" canType={false} />)
    expect(screen.queryByLabelText('Type to the session')).toBeNull()
  })
})

describe('ChatView: a turn at work', () => {
  const reply = (id: number, text: string): Event => ({ ...msg(id), source: 'transcript', kind: 'turn.assistant', payload: { text } })
  const stop = (id: number): Event => ({ ...msg(id), kind: 'agent.stop', payload: {} })

  it('a reply whose words are merged in after its first line shows within a couple of seconds of the update', async () => {
    store.events = [msg(1, 'what is 6 times 7?')]
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toEqual([1]))
    // The first transcript line of the reply is its thinking: no words, and
    // so no message — but it is the row the turn's cost is on.
    await deliver([reply(2, '')])
    expect(renderedIds()).toEqual([1])
    const at = performance.now()
    act(() => { live.handle({ type: 'event_update', data: reply(2, 'It is 42.') }) })
    await screen.findByText('It is 42.', undefined, { timeout: 2000 })
    expect(performance.now() - at).toBeLessThan(2000)
    expect(renderedIds()).toEqual([1, 2])
  })

  // The owner's Chat, 2026-11-26, as his daemon stored it: the Stop hook
  // (id 1229299, 15:44:36) is written before the reply's transcript row
  // (id 1229300, 15:44:34), and that row's event frame and the update with
  // its words reach the chat in one batch. Only the prompt showed.
  const owners = () => {
    const at = (t: string) => `2026-11-26T15:${t}+02:00`
    const spawn: Event = { id: 1229253, ts: at('43:44.072'), session_id: 's', source: 'hook', kind: 'agent.spawn', payload: { source: 'startup' } }
    const user: Event = { id: 1229291, ts: at('44:29.542'), session_id: 's', source: 'hook', kind: 'turn.user', payload: { prompt: 'Can a promo code be made for this?' } }
    const stopped: Event = { id: 1229299, ts: at('44:36.71'), session_id: 's', source: 'hook', kind: 'agent.stop', payload: { last_assistant_message: 'No, that will not work.' } }
    const answer = (text: string): Event => ({
      id: 1229300, ts: at('44:34.04'), session_id: 's', source: 'transcript', kind: 'turn.assistant',
      payload: { _from: 'transcript', message_id: 'msg_1', model: 'claude-haiku-5-5', sidechain: false, text, tools: null },
    })
    return { spawn, user, stopped, answer }
  }

  it('a reply stored after its Stop, whose words come in the same batch as its row, shows live', async () => {
    const { spawn, user, stopped, answer } = owners()
    store.events = [spawn, user]
    render(<ChatView sessionId="s" canType={false} chat />)
    await waitFor(() => expect(renderedIds()).toEqual([1229291]))
    await deliver([stopped])
    await act(async () => {
      live.handle({ type: 'event', data: answer('') })
      live.handle({ type: 'event_update', data: answer('No, that will not work.') })
      await new Promise((r) => setTimeout(r, 40))
    })
    expect(await screen.findByText('No, that will not work.')).toBeInTheDocument()
    expect(renderedIds()).toEqual([1229291, 1229300])
  })

  it('the same reply, opened after it landed: shown', async () => {
    const { spawn, user, stopped, answer } = owners()
    store.events = [spawn, user, stopped, answer('No, that will not work.')]
    render(<ChatView sessionId="s" canType={false} chat />)
    expect(await screen.findByText('No, that will not work.')).toBeInTheDocument()
    expect(renderedIds()).toEqual([1229291, 1229300])
  })

  it('a bare address in a reply is a link that opens in a new tab', async () => {
    store.events = [msg(1, 'where is it?'), reply(2, 'Here: https://claude.ai/artifact/XUWK6T8BAtS4msXnSYrbyY.')]
    render(<ChatView sessionId="s" canType={false} />)
    const a = await screen.findByRole('link', { name: 'https://claude.ai/artifact/XUWK6T8BAtS4msXnSYrbyY' })
    expect(a).toHaveAttribute('href', 'https://claude.ai/artifact/XUWK6T8BAtS4msXnSYrbyY')
    expect(a).toHaveAttribute('target', '_blank')
    expect(a).toHaveAttribute('rel', 'noreferrer noopener')
  })

  it('a refetch carries the merged words too', async () => {
    store.events = [msg(1, 'hi'), reply(2, '')]
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toEqual([1]))
    store.events = [msg(1, 'hi'), reply(2, 'Hello there.')]
    await act(async () => { live.handle({ type: 'reset', data: { seq: 1 } }); await new Promise((r) => setTimeout(r, 40)) })
    expect(await screen.findByText('Hello there.')).toBeInTheDocument()
  })

  it('says it is thinking from the prompt, names the call it runs, and goes at the Stop', async () => {
    const clock = vi.spyOn(Date, 'now').mockReturnValue(BASE + 60_000)
    onTestFinished(() => clock.mockRestore())
    store.events = [msg(1, 'run the tests')]
    render(<ChatView sessionId="s" canType={false} agent="claude" />)
    expect(await screen.findByText('Claude is thinking…')).toBeInTheDocument()
    expect(document.querySelector('[data-chat-working="working"]')).not.toBeNull()
    await deliver([{ ...msg(2), kind: 'tool.pre', tool: 'Bash', payload: { tool_name: 'Bash', tool_use_id: 't1', tool_input: { command: 'npm test' } } }])
    expect(screen.getByRole('status')).toHaveTextContent('Running npm test')
    await deliver([{ ...msg(3), kind: 'tool.post', tool: 'Bash', payload: { tool_use_id: 't1', tool_response: 'ok' } }])
    expect(screen.getByText('Claude is thinking…')).toBeInTheDocument()
    await deliver([reply(4, 'All green.'), stop(5)])
    expect(document.querySelector('[data-chat-working]')).toBeNull()
  })

  // The owner, 2026-11-27 (translated): "on the phone I see the session status 'done'".
  it('after the Stop, says what background work the session still waits on', async () => {
    store.events = [msg(1, 'review it'), reply(2, 'A reviewer is on it.'), stop(3)]
    render(<ChatView sessionId="s" canType={false} agent="claude" background="Background · 1 agent" />)
    expect(await screen.findByText('Background · 1 agent')).toBeInTheDocument()
    expect(document.querySelector('[data-chat-working="background"]')).not.toBeNull()
    expect(screen.queryByText('Claude is thinking…')).toBeNull()
  })

  it('a turn with no event for 15 minutes says the agent stopped answering, and Send again types it in now', async () => {
    const clock = vi.spyOn(Date, 'now').mockReturnValue(BASE + 2 * 86_400_000)
    onTestFinished(() => clock.mockRestore())
    store.busy = true
    store.events = [msg(1, 'write it short')]
    render(<ChatView sessionId="s" canType agent="claude" />)
    const card = await waitFor(() => {
      const el = document.querySelector('[data-chat-working="stalled"]')
      expect(el).not.toBeNull()
      return el as HTMLElement
    })
    expect(card).toHaveTextContent('No reply from Claude since')
    expect(card).toHaveTextContent('Nothing has happened in this session for 47 hours.')
    expect(screen.queryByText('Claude is thinking…')).toBeNull()
    expect(screen.getByRole('button', { name: 'Open terminal' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Send again' }))
    // The daemon holds it for the turn that never ends; Send again types it in anyway.
    await waitFor(() => expect(store.calls.some((c) => c.startsWith('now '))).toBe(true))
    expect(store.inputs).toEqual(['write it short', '\r'])
  })

  // A build or a test suite runs for half an hour with nothing logged: that is work, not a stall.
  it('a call still running after 15 minutes keeps its Working line and clock, not the stalled card', async () => {
    const clock = vi.spyOn(Date, 'now').mockReturnValue(BASE + 25 * 60_000)
    onTestFinished(() => clock.mockRestore())
    store.events = [msg(1, 'run the e2e'), { ...msg(2), kind: 'tool.pre', tool: 'Bash', payload: { tool_name: 'Bash', tool_use_id: 't1', tool_input: { command: 'make e2e' } } }]
    render(<ChatView sessionId="s" canType={false} agent="claude" />)
    await waitFor(() => expect(document.querySelector('[data-chat-working="working"]')).not.toBeNull())
    expect(screen.getByRole('status')).toHaveTextContent('Running make e2e')
    expect(document.querySelector('[data-chat-working="stalled"]')).toBeNull()
  })

  // The owner, 2026-12-15 (translated): the stalled banner needs a dismiss.
  it('Dismiss puts the stalled card away for that quiet stretch, leaving one faint line', async () => {
    const clock = vi.spyOn(Date, 'now').mockReturnValue(BASE + 30 * 60_000)
    onTestFinished(() => clock.mockRestore())
    store.events = [msg(1, 'quiet one')]
    // Its own session id: what is dismissed is kept for the page's life.
    const { unmount } = render(<ChatView sessionId="s-dismiss" canType={false} agent="codex" />)
    await waitFor(() => expect(document.querySelector('[data-chat-working="stalled"]')).not.toBeNull())
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss the no-reply notice' }))
    await waitFor(() => expect(document.querySelector('[data-chat-working="stalled"]')).toBeNull())
    const line = document.querySelector('[data-chat-working="stalled-dismissed"]')
    expect(line).toHaveTextContent('No reply from Codex since')
    expect(screen.queryByRole('button', { name: 'Open terminal' })).toBeNull()
    // Opening the chat again keeps it away.
    unmount()
    render(<ChatView sessionId="s-dismiss" canType={false} agent="codex" />)
    await waitFor(() => expect(document.querySelector('[data-chat-working="stalled-dismissed"]')).not.toBeNull())
    expect(document.querySelector('[data-chat-working="stalled"]')).toBeNull()
  })

  it('a session that cannot be typed into offers only the terminal when it stalls', async () => {
    const clock = vi.spyOn(Date, 'now').mockReturnValue(BASE + 20 * 60_000)
    onTestFinished(() => clock.mockRestore())
    store.events = [msg(1, 'hello')]
    render(<ChatView sessionId="s" canType={false} agent="claude" />)
    await waitFor(() => expect(document.querySelector('[data-chat-working="stalled"]')).not.toBeNull())
    expect(screen.getByText(/Nothing has happened in this session for 19 minutes/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Send again' })).toBeNull()
  })

  it('a permission prompt that blocks the turn says so, with its card in the chat', async () => {
    store.prompt = true
    store.events = [msg(1, 'delete the build folder')]
    // The prompt is asked for once the live socket is open (usePermission).
    act(() => { (live as unknown as { set: (p: object) => void }).set({ conn: 'open' }) })
    render(<ChatView sessionId="s" canType agent="claude" prompt />)
    expect(await screen.findByText('Waiting for your permission')).toBeInTheDocument()
    expect(document.querySelector('[data-chat-working="permission"]')).not.toBeNull()
    expect(document.querySelector('[data-chat-permission]')).not.toBeNull()
  })

  it('an ended session shows no working line', async () => {
    store.events = [msg(1, 'hello')]
    render(<ChatView sessionId="s" canType={false} ended />)
    await waitFor(() => expect(renderedIds()).toEqual([1]))
    expect(document.querySelector('[data-chat-working]')).toBeNull()
  })

  it('a pasted block is a quiet block, folded when long, between the words around it', async () => {
    const pasted = Array.from({ length: 10 }, (_, i) => `line ${i + 1}`).join('\n')
    store.events = [msg(1, `look at this:\n<pasted_content id="p1">\n${pasted}\n</pasted_content id="p1">\nwhat is wrong?`), stop(2)]
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toEqual([1]))
    const bubble = log().querySelector('[data-msg-id="1"]')!
    expect(bubble.textContent).not.toContain('pasted_content')
    expect(bubble.textContent).toContain('look at this:')
    expect(bubble.textContent).toContain('what is wrong?')
    const block = bubble.querySelector('[data-pasted]')!
    expect(block.textContent).toContain('Pasted · 10 lines')
    expect(block.textContent).toContain('line 6')
    expect(block.textContent).not.toContain('line 7')
    fireEvent.click(screen.getByRole('button', { name: 'Show 4 more lines' }))
    expect(block.textContent).toContain('line 10')
  })

  it('a video tile keeps its first frame as a picture and lets go of the file, so the rest is never read', async () => {
    const path = '/tmp/rec/clip.mp4'
    store.events = [msg(1, `"${path}"`), stop(2)]
    const ctx = vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ drawImage: vi.fn() } as unknown as CanvasRenderingContext2D)
    const url = vi.spyOn(HTMLCanvasElement.prototype, 'toDataURL').mockReturnValue('data:image/jpeg;base64,AAAA')
    const load = vi.spyOn(HTMLMediaElement.prototype, 'load').mockImplementation(() => {})
    try {
      render(<ChatView sessionId="s" canType={false} />)
      await waitFor(() => expect(renderedIds()).toEqual([1]))
      const tile = log().querySelector('[data-video-tile]')!
      const video = tile.querySelector('video')!
      Object.defineProperty(video, 'videoWidth', { configurable: true, value: 1280 })
      Object.defineProperty(video, 'videoHeight', { configurable: true, value: 720 })
      fireEvent.loadedData(video)
      expect(video.hasAttribute('src')).toBe(false)
      expect(load).toHaveBeenCalled()
      expect(tile.querySelector('video')).toBeNull()
      expect(tile.querySelector('img')!.getAttribute('src')).toBe('data:image/jpeg;base64,AAAA')
      // Letting go fires no fallback: the tile stays.
      fireEvent.error(video)
      expect(log().querySelector('[data-video-tile]')).not.toBeNull()
    } finally {
      ctx.mockRestore(); url.mockRestore(); load.mockRestore()
    }
  })

  it('a video path in a prompt is a picture of the video that opens it in the system player, and its path again when it cannot be read', async () => {
    const { api } = await import('@/lib/api')
    const open = vi.spyOn(api, 'openVideo').mockResolvedValue(undefined)
    const path = '/Users/me/Library/Application Support/caprock/paste/drop-1/Screen Recording.mov'
    store.events = [msg(1, `"${path}" what goes wrong here?`), stop(2)]
    render(<ChatView sessionId="s" canType={false} />)
    await waitFor(() => expect(renderedIds()).toEqual([1]))
    const bubble = log().querySelector('[data-msg-id="1"]')!
    const tile = bubble.querySelector('[data-video-tile]')!
    expect(tile).not.toBeNull()
    const video = tile.querySelector('video')!
    expect(video.getAttribute('src')).toBe(`/v1/events/1/video?path=${encodeURIComponent(path)}#t=0.1`)
    // The first frame and nothing more: no controls, no autoplay, muted.
    expect(video.getAttribute('preload')).toBe('metadata')
    expect(video.hasAttribute('controls')).toBe(false)
    expect(video.hasAttribute('autoplay')).toBe(false)
    expect(video.muted).toBe(true)
    expect(tile.textContent).toContain('Screen Recording.mov')
    // A click opens the file in the default player; nothing plays here.
    const play = vi.spyOn(HTMLMediaElement.prototype, 'play')
    fireEvent.click(screen.getByRole('button', { name: 'Open Screen Recording.mov in the default player' }))
    expect(open).toHaveBeenCalledWith(1, path)
    expect(play).not.toHaveBeenCalled()
    play.mockRestore()
    open.mockRestore()
    expect(bubble.textContent).toContain('what goes wrong here?')
    expect(bubble.textContent).not.toContain(path)
    // A length once the metadata is in.
    Object.defineProperty(video, 'duration', { configurable: true, value: 83.4 })
    fireEvent.loadedMetadata(video)
    expect(tile.textContent).toContain('1:23')
    // A file gone, or a codec the webview cannot play: the path as typed.
    fireEvent.error(video)
    expect(bubble.querySelector('[data-video-tile]')).toBeNull()
    expect(bubble.querySelector('[data-video-fallback]')!.textContent).toBe(`"${path}"`)
  })
})

describe('ChatView: on a phone', () => {
  const reply = (id: number, text: string): Event => ({ ...msg(id), source: 'transcript', kind: 'turn.assistant', payload: { text } })
  afterEach(() => vi.unstubAllGlobals())

  it('a reply is Markdown: its code is a block, and no invisible 2nd Brain button sits under it', async () => {
    store.events = [msg(1, 'show me'), reply(2, 'Here:\n\n```go\nfunc main() {}\n```\n\n1. one\n2. two')]
    render(<ChatView sessionId="s" canType={false} phone />)
    await screen.findByText('func main() {}')
    expect(log().querySelector('pre')?.textContent).toBe('func main() {}')
    expect(log().querySelector('[data-brain-drop]')).toBeNull()
    expect(log().querySelector('[data-phone-reply]')).not.toBeNull()
  })

  it('an Orca agent\'s ::orca-visual line is its page, in the reply, on the desktop and the phone', async () => {
    const seen: string[] = []
    const actual = await import('@/lib/api')
    const spy = vi.spyOn(actual.api, 'sessionVisual').mockImplementation(async (id, file) => {
      seen.push(`${id}/${file}`)
      return { file, html: '<p>three frames</p>', missing: [] }
    })
    onTestFinished(() => spy.mockRestore())
    const text = 'Three frames.\n\n::orca-visual{file="snegir.html" title="Bullfinch: three styles"}\n\nI would take plasticine.'
    store.events = [msg(1, 'show me'), reply(2, text)]
    const { unmount } = render(<ChatView sessionId="s" canType={false} />)
    const frame = await screen.findByTitle('Bullfinch: three styles')
    expect(frame.tagName).toBe('IFRAME')
    expect(log().textContent).not.toContain('::orca-visual')
    expect(log().textContent).toContain('I would take plasticine.')
    unmount()
    render(<ChatView sessionId="s" canType={false} phone />)
    await screen.findByTitle('Bullfinch: three styles')
    expect(seen).toContain('s/snegir.html')
  })

  it('the desktop chat keeps its renderer and its hover button', async () => {
    store.events = [msg(1, 'show me'), reply(2, 'Here:\n\n```go\nfunc main() {}\n```')]
    render(<ChatView sessionId="s" canType={false} />)
    await screen.findByText(/func main/)
    expect(log().querySelector('[data-phone-reply]')).toBeNull()
    expect(log().querySelector('[data-brain-drop]')).not.toBeNull()
  })

  it('dragging the conversation puts the keyboard away', async () => {
    vi.stubGlobal('matchMedia', (q: string) => ({ matches: q.includes('pointer: coarse'), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList)
    store.events = [msg(1, 'hi')]
    render(<ChatView sessionId="s" canType phone />)
    await screen.findByText('hi')
    const field = screen.getByLabelText('Type to the session')
    act(() => field.focus())
    // A tap is not a drag.
    fireEvent.touchStart(log(), { touches: [{ clientX: 50, clientY: 200 }] })
    fireEvent.touchMove(log(), { touches: [{ clientX: 50, clientY: 203 }] })
    expect(document.activeElement).toBe(field)
    fireEvent.touchMove(log(), { touches: [{ clientX: 50, clientY: 230 }] })
    expect(document.activeElement).not.toBe(field)
  })
})

describe('ChatView: what you send', () => {
  it('your bubble is there at once with Sending…, then Sent ✓, and gives way to the session\'s record of it', async () => {
    let release!: () => void
    const gate = new Promise<void>((r) => { release = r })
    const { api } = await import('@/lib/api')
    const real = api.queueSend
    const spy = vi.spyOn(api, 'queueSend').mockImplementation(async (id: string, text: string) => { await gate; return real(id, text) })
    try {
      render(<ChatView sessionId="s" canType />)
      await screen.findByText('No messages yet')
      fireEvent.change(screen.getByLabelText('Type to the session'), { target: { value: 'are you there?' } })
      fireEvent.click(screen.getByRole('button', { name: 'Send' }))
      // "At once" is the click's own render, not a wall-clock bound: no
      // await, no timer, while the gate still holds the send. A 100 ms bound
      // measured the runner under a full suite (137 and 205 ms), not the
      // bubble; this one fails the moment the bubble waits for anything.
      const bubble = screen.getByText('are you there?', { selector: '[data-outgoing] div' })
      expect(bubble.closest('[data-outgoing]')!.textContent).toContain('Sending…')
      await act(async () => { release(); await new Promise((r) => setTimeout(r, 20)) })
      expect(await screen.findByText('Sent ✓')).toBeInTheDocument()
      // The session records the prompt: one bubble, the real one.
      await deliver([msg(1, 'are you there?')])
      await waitFor(() => expect(document.querySelector('[data-outgoing]')).toBeNull())
      expect(renderedIds()).toEqual([1])
    } finally {
      spy.mockRestore()
    }
  })

  // Owner, 2026-12-01, translated: "I don't see this message in the chat, but
  // I do see Fix CI's. It should show up so a person understands where it was
  // sent from."
  it('a Resolve conflict sent from the CI block is this chat\'s bubble at once, with where it came from, and so is its record', async () => {
    let release!: () => void
    const gate = new Promise<void>((r) => { release = r })
    const { api } = await import('@/lib/api')
    const { sendFromApp } = await import('@/lib/appSend')
    const real = api.queueSend
    const spy = vi.spyOn(api, 'queueSend').mockImplementation(async (id: string, text: string) => { await gate; return real(id, text) })
    try {
      render(<ChatView sessionId="s" canType />)
      await screen.findByText('No messages yet')
      const text = 'Pull request #1201 has merge conflicts with master.'
      let sent!: Promise<unknown>
      act(() => { sent = sendFromApp('s', text, 'from CI · Resolve conflict on #1201') })
      const bubble = screen.getByText(text, { selector: '[data-outgoing] div' }).closest('[data-outgoing]')!
      expect(bubble.textContent).toContain('Sending…')
      expect(bubble.querySelector('[data-outgoing-origin]')).toHaveTextContent('from CI · Resolve conflict on #1201')
      await act(async () => { release(); await sent; await new Promise((r) => setTimeout(r, 20)) })
      expect(await screen.findByText('Sent ✓')).toBeInTheDocument()
      await deliver([msg(1, text)])
      await waitFor(() => expect(document.querySelector('[data-outgoing]')).toBeNull())
      expect(document.querySelector('[data-msg-id="1"] [data-msg-origin]')).toHaveTextContent('from CI · Resolve conflict on #1201')
      expect(spy).toHaveBeenCalledTimes(1)
    } finally {
      spy.mockRestore()
    }
  })

  it('a message the daemon refuses stays as its bubble, Not sent, once, and Retry sends it again', async () => {
    const { api } = await import('@/lib/api')
    const real = api.queueSend
    const spy = vi.spyOn(api, 'queueSend').mockRejectedValueOnce(new Error('offline'))
    try {
      render(<ChatView sessionId="s" canType />)
      await screen.findByText('No messages yet')
      fireEvent.change(screen.getByLabelText('Type to the session'), { target: { value: 'hello' } })
      fireEvent.click(screen.getByRole('button', { name: 'Send' }))
      expect(await screen.findByText('Not sent')).toBeInTheDocument()
      expect(document.querySelector('[data-outgoing="failed"]')!.textContent).toContain('hello')
      // One place says it, not two: the composer holds no copy.
      expect(screen.queryByText(/^Not sent — /)).toBeNull()
      expect(screen.getAllByRole('button', { name: 'Retry' })).toHaveLength(1)
      // Kept for a reload of the page.
      expect(sessionStorage.getItem('caprock.chat.failed.s')).toBe('["hello"]')
      spy.mockImplementation(real)
      fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
      expect(await screen.findByText('Sent ✓')).toBeInTheDocument()
      expect(store.inputs).toEqual(['hello', '\r'])
      expect(sessionStorage.getItem('caprock.chat.failed.s')).toBeNull()
    } finally {
      spy.mockRestore()
    }
  })

  it('a failed message survives a reload, and Edit puts it back in the field', async () => {
    sessionStorage.setItem('caprock.chat.failed.s', JSON.stringify(['fix the build']))
    try {
      render(<ChatView sessionId="s" canType />)
      await screen.findByText('No messages yet')
      expect(document.querySelector('[data-outgoing="failed"]')!.textContent).toContain('fix the build')
      fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
      expect(screen.getByLabelText('Type to the session')).toHaveValue('fix the build')
      expect(document.querySelector('[data-outgoing]')).toBeNull()
    } finally {
      sessionStorage.clear()
    }
  })
})

describe('ChatView: a message the agent holds until its turn ends', () => {
  // A daemon from 2026-12-01 on: what it typed in, until the session records it.
  async function typedDaemon(list: { id: number; text: string; at: string }[], unrecorded?: { id: number; text: string; at: string }[]) {
    const { api } = await import('@/lib/api')
    const view = (id: string) => ({ session_id: id, messages: [], waiting: '' as const, typed: list, ...(unrecorded ? { unrecorded } : {}) })
    const q = vi.spyOn(api, 'queue').mockImplementation(async (id: string) => view(id))
    const s = vi.spyOn(api, 'queueSend').mockImplementation(async (id: string, text: string) => {
      store.inputs.push(text, '\r')
      const t = { id: list.length + 1, text, at: new Date().toISOString() }
      list.push(t)
      return { sent: true, typed: t, queue: view(id) }
    })
    return () => { q.mockRestore(); s.mockRestore() }
  }

  it('sent while the agent works: Queued at once, then one bubble once the transcript has it', async () => {
    const restore = await typedDaemon([])
    try {
      // A turn is running: the prompt, then a tool call, and no Stop.
      store.events = [msg(1, 'refactor the parser'), { ...msg(2, ''), kind: 'tool.pre', tool: 'Bash', payload: { tool_name: 'Bash', tool_input: { command: 'make test' }, tool_use_id: 't1' } } as unknown as Event]
      render(<ChatView sessionId="s" canType />)
      await screen.findByText('refactor the parser')
      fireEvent.change(screen.getByLabelText('Type to the session'), { target: { value: 'then commit' } })
      fireEvent.click(screen.getByRole('button', { name: 'Send' }))
      await waitFor(() => expect(document.querySelector('[data-outgoing="queued"]')).not.toBeNull())
      expect(screen.getByText('Queued — goes in after the current turn')).toBeInTheDocument()
      // The turn ends and Claude Code records it: one bubble, the real one.
      await deliver([msg(5, 'then commit')])
      await waitFor(() => expect(document.querySelector('[data-outgoing]')).toBeNull())
      expect(screen.getAllByText('then commit')).toHaveLength(1)
    } finally {
      restore()
    }
  })

  it('a new session that took nothing in says so, with the terminal a click away, never Queued (2026-12-23)', async () => {
    const restore = await typedDaemon([{ id: 1, text: 'make a video', at: new Date(Date.now() - 60_000).toISOString() }])
    try {
      store.events = []
      const onOpenTerminal = vi.fn()
      render(<ChatView sessionId="s" canType onOpenTerminal={onOpenTerminal} />)
      await waitFor(() => expect(document.querySelector('[data-outgoing="untaken"]')?.textContent).toContain('make a video'))
      expect(screen.queryByText('Queued — goes in after the current turn')).toBeNull()
      fireEvent.click(screen.getByRole('button', { name: 'Show terminal' }))
      expect(onOpenTerminal).toHaveBeenCalled()
    } finally {
      restore()
    }
  })

  it('a page loaded again shows what the daemon typed and the session has not recorded', async () => {
    const restore = await typedDaemon([{ id: 4, text: 'and open a PR', at: new Date().toISOString() }])
    try {
      store.events = [msg(1, 'refactor the parser'), { ...msg(2, ''), kind: 'tool.pre', tool: 'Bash', payload: { tool_name: 'Bash', tool_input: { command: 'make test' }, tool_use_id: 't1' } } as unknown as Event]
      render(<ChatView sessionId="s" canType />)
      await waitFor(() => expect(document.querySelector('[data-outgoing="queued"]')?.textContent).toContain('and open a PR'))
    } finally {
      restore()
    }
  })

  // Claude Code took it into the running turn: the transcript records it as
  // a queued_command attachment, a turn.user marked queued, and no user line.
  it('taken in mid-turn: the bubble stays until the queued record shows, then that is the one message, once', async () => {
    const list: { id: number; text: string; at: string }[] = []
    const restore = await typedDaemon(list, [])
    try {
      store.events = [msg(1, 'refactor the parser'), { ...msg(2, ''), kind: 'tool.pre', tool: 'Bash', payload: { tool_name: 'Bash', tool_input: { command: 'make test' }, tool_use_id: 't1' } } as unknown as Event]
      render(<ChatView sessionId="s" canType />)
      await screen.findByText('refactor the parser')
      fireEvent.change(screen.getByLabelText('Type to the session'), { target: { value: 'also check the logs' } })
      fireEvent.click(screen.getByRole('button', { name: 'Send' }))
      await waitFor(() => expect(document.querySelector('[data-outgoing="queued"]')).not.toBeNull())
      // The daemon settles it by the record before this page sees it: its
      // list lets it go. The bubble stays (no silent gap) …
      list.length = 0
      await act(async () => {
        live.handle({ type: 'queue', data: { session_id: 's', messages: [], waiting: 'turn', typed: [], unrecorded: [] } })
        await new Promise((r) => setTimeout(r, 40))
      })
      expect(document.querySelector('[data-outgoing]')?.textContent).toContain('also check the logs')
      // … until the record lands: a hook at the Enter and the attachment,
      // the same words twice in one turn, read as one message.
      await deliver([
        { ...msg(6, 'also check  the logs'), source: 'hook' },
        { ...msg(7, 'also check the logs'), source: 'transcript', payload: { prompt: 'also check the logs', queued: true } } as unknown as Event,
      ])
      await waitFor(() => expect(document.querySelector('[data-outgoing]')).toBeNull())
      expect(screen.getAllByText(/also check\s+the logs/)).toHaveLength(1)
    } finally {
      restore()
    }
  })

  it('its turn ended with no record: Sent — not shown in the transcript, with Dismiss, which a reload keeps', async () => {
    const restore = await typedDaemon([], [{ id: 8, text: 'and bump the version', at: new Date().toISOString() }])
    try {
      store.events = [msg(1, 'refactor the parser')]
      const { unmount } = render(<ChatView sessionId="s" canType />)
      await waitFor(() => expect(document.querySelector('[data-outgoing="unrecorded"]')?.textContent).toContain('and bump the version'))
      expect(screen.getByText('Sent — not shown in the transcript')).toBeInTheDocument()
      fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
      await waitFor(() => expect(document.querySelector('[data-outgoing]')).toBeNull())
      unmount()
      render(<ChatView sessionId="s" canType />)
      await screen.findByText('refactor the parser')
      await new Promise((r) => setTimeout(r, 40))
      expect(document.querySelector('[data-outgoing]')).toBeNull()
    } finally {
      restore()
      sessionStorage.clear()
    }
  })
})

describe('ChatView: after /clear', () => {
  it('shows each earlier part above the session, with the divider a /clear leaves', async () => {
    const { api } = await import('@/lib/api')
    const before = (id: number, sid: string): Event => ({ ...msg(id, `before ${id}`), session_id: sid })
    const parts: Record<string, Event[]> = { a: [before(1, 'a')], b: [before(2, 'b')], s: [msg(3, 'after')] }
    const spy = vi.spyOn(api, 'recentEvents').mockImplementation(async (id: string) => parts[id] ?? [])
    try {
      render(<ChatView sessionId="s" earlier={['a', 'b']} canType={false} />)
      await waitFor(() => expect(renderedIds()).toEqual([1, 2, 3]))
      const dividers = log().querySelectorAll('[data-cleared-divider]')
      expect(dividers).toHaveLength(2)
      expect(dividers[0]!.textContent).toBe(CLEARED_DIVIDER)
      // Each divider sits under its own part, above what came after the /clear.
      expect(log().querySelector('[data-cleared-part="b"]')!.textContent).toContain('before 2')
      expect(screen.getByText('start of conversation')).toBeInTheDocument()
    } finally {
      spy.mockRestore()
    }
  })
})

describe('ChatView: messages the session never got', () => {
  const und = (id: number, text: string) => ({ id, session_id: 's', text, created_at: BASE, updated_at: BASE, undelivered_at: BASE + 60_000 })

  it('an ended session shows each one as not sent, with Send to a new session, Copy and Delete', async () => {
    store.undelivered = [und(7, 'run the tests'), und(8, 'then commit')]
    render(<ChatView sessionId="s" canType={false} ended />)
    expect(await screen.findAllByText('Not sent: the session ended')).toHaveLength(2)
    expect(screen.getByText('run the tests')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Send to a new session: run the tests' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Copy the message: run the tests' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Send all 2 to a new session' })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Delete the message: then commit' }))
    await waitFor(() => expect(screen.queryByText('then commit')).toBeNull())
    expect(store.calls).toContain('cancel 8')
    // One left: no "send all".
    expect(screen.queryByRole('button', { name: /Send all/ })).toBeNull()
  })

  it('Send to a new session asks the daemon for that one; resumed under the same id the page stays', async () => {
    store.undelivered = [und(7, 'run the tests'), und(8, 'then commit')]
    render(<ChatView sessionId="s" canType={false} ended />)
    fireEvent.click(await screen.findByRole('button', { name: 'Send to a new session: run the tests' }))
    await waitFor(() => expect(store.calls).toContain('resend 7'))
    await waitFor(() => expect(screen.queryByText('run the tests')).toBeNull())
    expect(screen.getByText('then commit')).toBeInTheDocument()
  })

  it('Send all goes in one request, in order; a new id is opened', async () => {
    store.undelivered = [und(7, 'one'), und(8, 'two')]
    store.resendTo = 'n1'
    const opened: string[] = []
    render(<ChatView sessionId="s" canType={false} ended onResent={(id) => opened.push(id)} />)
    fireEvent.click(await screen.findByRole('button', { name: 'Send all 2 to a new session' }))
    await waitFor(() => expect(opened).toEqual(['n1']))
    expect(store.calls).toContain('resend all')
  })

  it('Copy puts the text on the clipboard', async () => {
    store.undelivered = [und(7, 'keep this')]
    const writeText = vi.fn(async () => {})
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    render(<ChatView sessionId="s" canType={false} ended />)
    fireEvent.click(await screen.findByRole('button', { name: 'Copy the message: keep this' }))
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('keep this'))
    expect(await screen.findByText('Copied')).toBeInTheDocument()
  })
})

// Owner, 2026-11-17: a file dropped on an open chat did nothing. It attaches
// as the Attach button does: the same chips, the same refusal line, the same
// bytes into the session.
describe('ChatView: a file dropped on the chat', () => {
  const chatRoot = () => document.querySelector('[data-chat-view]') as HTMLElement
  const EXE = "setup.exe can't be attached: .exe isn't a supported type. Photos, PDFs, text, Markdown, office, data and source files can."
  const dropPaths = (paths: string[], x: number, y: number) => act(() => {
    window.dispatchEvent(new CustomEvent(DROP_PATHS_EVENT, { detail: { paths, x, y } }))
  })

  it('in a browser, a drop shows where it goes and attaches the files as Attach does', async () => {
    render(<ChatView sessionId="s" canType />)
    const files = [new File(['# plan'], 'plan.md'), new File(['x'], 'IMG_0001.png', { type: 'image/png' })]
    fireEvent.dragOver(chatRoot(), { dataTransfer: { types: ['Files'], files: [], dropEffect: 'none' } })
    expect(screen.getByText('Drop to attach')).toBeInTheDocument()
    fireEvent.drop(chatRoot(), { dataTransfer: { types: ['Files'], files } })
    expect(screen.queryByText('Drop to attach')).toBeNull()
    expect(await screen.findByRole('button', { name: 'Remove plan.md' })).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: 'Remove Image 1' })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Type to the session'), { target: { value: 'look' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(store.inputs).toEqual(['"/data/paste/plan.md" ', '\x1b[200~ "/data/paste/IMG_0001.png"\x1b[201~', 'look', '\r']), { timeout: 1000 })
  })

  // 2026-12-28: a session on a server took no archive, and nothing over 10 MB.
  describe('in another computer\'s session', () => {
    const MACHINE = 'm'.repeat(43)
    beforeEach(() => history.replaceState(null, '', `/?machine=${MACHINE}`))
    afterEach(() => { history.replaceState(null, '', '/'); vi.restoreAllMocks() })

    it('Attach takes an archive: it goes into the session\'s folder there, other files as before', async () => {
      const sent = vi.spyOn(remoteDrop, 'sendTreeToMachine').mockResolvedValue(['/srv/app/dropped/site.zip'])
      render(<ChatView sessionId="s" canType />)
      const picker = screen.getByTestId('photo-picker')
      expect(picker).not.toHaveAttribute('accept')
      fireEvent.change(picker, { target: { files: [new File(['# plan'], 'plan.md'), new File(['zip'], 'site.zip')] } })
      expect(await screen.findByRole('button', { name: 'Remove site.zip' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Remove plan.md' })).toBeInTheDocument()
      expect(sent).toHaveBeenCalledTimes(1)
      expect(sent.mock.calls[0]![0]).toBe('s')
      expect(sent.mock.calls[0]![1].files.map((f) => f.file.name)).toEqual(['site.zip'])
      fireEvent.click(screen.getByRole('button', { name: 'Send' }))
      await waitFor(() => expect(store.inputs).toEqual(['"/data/paste/plan.md" ', '"/srv/app/dropped/site.zip" ', '\r']), { timeout: 1000 })
    })

    it('says why one did not arrive', async () => {
      vi.spyOn(remoteDrop, 'sendTreeToMachine').mockRejectedValue(new Error('1.4 GB: a drop takes at most 1 GB'))
      render(<ChatView sessionId="s" canType />)
      fireEvent.change(screen.getByTestId('photo-picker'), { target: { files: [new File(['zip'], 'site.zip')] } })
      expect((await screen.findByRole('alert')).textContent).toBe('site.zip: not added — 1.4 GB: a drop takes at most 1 GB')
    })

    it('in the app, dropped paths are this machine\'s: the files go there and their paths there attach', async () => {
      const sent = vi.spyOn(remoteDrop, 'sendPathsToMachine').mockResolvedValue(['/srv/app/dropped/site.zip', '/srv/app/dropped/plan.md'])
      render(<ChatView sessionId="s" canType />)
      dropPaths(['/Users/u/site.zip', '/Users/u/plan.md'], 50, 10)
      expect(await screen.findByRole('button', { name: 'Remove site.zip' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Remove plan.md' })).toBeInTheDocument()
      expect(sent.mock.calls[0]!.slice(0, 3)).toEqual([MACHINE, 's', ['/Users/u/site.zip', '/Users/u/plan.md']])
    })
  })

  it('in a browser, a refused file gets the line Attach gives it', async () => {
    render(<ChatView sessionId="s" canType />)
    fireEvent.drop(chatRoot(), { dataTransfer: { types: ['Files'], files: [new File(['x'], 'setup.exe')] } })
    expect((await screen.findByRole('alert')).textContent).toBe(EXE)
    expect(screen.queryByRole('list', { name: 'Attachments' })).toBeNull()
  })

  it('in the app, the drop under the point attaches as Attach does: an image and a document read by the shell, each by a short name', async () => {
    const read = vi.spyOn(shell, 'readDroppedImage').mockResolvedValue(new Uint8Array([1, 2, 3]).buffer)
    const readFile = vi.spyOn(shell, 'readDroppedFile').mockResolvedValue(new TextEncoder().encode('# plan').buffer as ArrayBuffer)
    render(<ChatView sessionId="s" canType />)
    dropPaths(['/Users/u/plan.md', '/Users/u/shot.png', '/Users/u/setup.exe'], 50, 10)
    expect(await screen.findByRole('button', { name: 'Remove plan.md' })).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: 'Remove Image 1' })).toBeInTheDocument()
    expect(readFile).toHaveBeenCalledWith('/Users/u/plan.md')
    expect(read).toHaveBeenCalledWith('/Users/u/shot.png')
    expect((await screen.findByRole('alert')).textContent).toBe(EXE)
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    // Both saved by the daemon, as a picked file is: never the absolute path.
    await waitFor(() => expect(store.inputs).toEqual(['"/data/paste/plan.md" ', '\x1b[200~ "/data/paste/shot.png"\x1b[201~', '\r']), { timeout: 1000 })
    read.mockRestore()
    readFile.mockRestore()
  })

  it('in the app, a document over 10 MB gets the line Attach gives it', async () => {
    const readFile = vi.spyOn(shell, 'readDroppedFile').mockRejectedValue('over 10 MB')
    render(<ChatView sessionId="s" canType />)
    dropPaths(['/Users/u/big.pdf'], 50, 10)
    expect((await screen.findByRole('alert')).textContent).toBe('big.pdf is over 10 MB')
    expect(screen.queryByRole('list', { name: 'Attachments' })).toBeNull()
    readFile.mockRestore()
  })

  it('in an app without read_dropped_file (an older shell), a document still attaches by its path', async () => {
    const read = vi.spyOn(shell, 'readDroppedImage').mockResolvedValue(new Uint8Array([1, 2, 3]).buffer)
    const readFile = vi.spyOn(shell, 'readDroppedFile').mockRejectedValue('Command read_dropped_file not allowed by ACL')
    render(<ChatView sessionId="s" canType />)
    expect(chatRoot().hasAttribute(DROP_ZONE_ATTR)).toBe(true)
    dropPaths(['/Users/u/plan.md', '/Users/u/shot.png', '/Users/u/setup.exe'], 50, 10)
    expect(await screen.findByRole('button', { name: 'Remove plan.md' })).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: 'Remove Image 1' })).toBeInTheDocument()
    expect(read).toHaveBeenCalledWith('/Users/u/shot.png')
    expect((await screen.findByRole('alert')).textContent).toBe(EXE)
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    // The document as the app's terminal types it; the image as Attach saves it.
    await waitFor(() => expect(store.inputs).toEqual(['"/Users/u/plan.md" ', '\x1b[200~ "/data/paste/shot.png"\x1b[201~', '\r']), { timeout: 1000 })
    read.mockRestore()
    readFile.mockRestore()
  })

  it("in the app, a drop off the chat or under a dialog is not the chat's", async () => {
    render(<ChatView sessionId="s" canType />)
    dropPaths(['/Users/u/plan.md'], 500, 10)
    const backdrop = document.createElement('div')
    backdrop.setAttribute('data-dialog-backdrop', '')
    document.body.appendChild(backdrop)
    dropPaths(['/Users/u/plan.md'], 50, 10)
    await act(async () => { await new Promise((r) => setTimeout(r, 30)) })
    backdrop.remove()
    expect(screen.queryByRole('list', { name: 'Attachments' })).toBeNull()
  })

  it('takes no drop when it cannot be typed into', async () => {
    render(<ChatView sessionId="s" canType={false} ended />)
    expect(chatRoot().hasAttribute(DROP_ZONE_ATTR)).toBe(false)
    fireEvent.dragOver(chatRoot(), { dataTransfer: { types: ['Files'], files: [] } })
    expect(screen.queryByText('Drop to attach')).toBeNull()
    dropPaths(['/Users/u/plan.md'], 50, 10)
    await act(async () => { await new Promise((r) => setTimeout(r, 30)) })
    expect(store.inputs).toEqual([])
    expect(screen.queryByRole('list', { name: 'Attachments' })).toBeNull()
  })
})
