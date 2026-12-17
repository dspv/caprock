import { describe as d, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { describe, SessionScreen, TIMELINE_HELD } from './Session'
import { live } from '@/lib/live'
import { SessionCard } from './Now'
import { writeCache } from '@/lib/swr'
import { clearShared } from '@/lib/refresh'
import type { DiffResult, Event, SessionDetail, SessionSummary } from '@/lib/api'

const detail = vi.hoisted(() => ({ value: {} as SessionDetail }))
const diffResult = vi.hoisted(() => ({ value: {} as DiffResult }))
const earlier = vi.hoisted(() => ({ value: [] as Event[] }))
const earlierCalls = vi.hoisted(() => ({ value: [] as { before: number; limit: number }[] }))
const termsMade = vi.hoisted(() => ({ n: 0 }))
const diffCalls = vi.hoisted(() => ({ n: 0 }))
const signals = vi.hoisted(() => ({ value: [] as [string, string][] }))
/** When set, the session answers only once it resolves: a busy daemon. */
const sessionGate = vi.hoisted(() => ({ wait: undefined as Promise<void> | undefined }))
/** The same for the diff. */
const diffGate = vi.hoisted(() => ({ wait: undefined as Promise<void> | undefined }))

// SessionScreen mounts the Terminal tab, and xterm asks jsdom for a canvas
// context it does not have. The failure is noise rather than a defect — the
// terminal is exercised in Terminal.test.tsx — but it is printed as an
// unhandled error, and an error nobody can act on trains people to ignore the
// ones they can.
vi.mock('@xterm/xterm', () => ({
  Terminal: class {
    options: Record<string, unknown> = {}
    constructor() { termsMade.n++ }
    open() {}
    write() {}
    dispose() {}
    focus() {}
    loadAddon() {}
    registerLinkProvider() { return { dispose() {} } }
    onData() { return { dispose() {} } }
    onResize() { return { dispose() {} } }
    attachCustomKeyEventHandler() {}
    get element() { return null }
  },
}))
vi.mock('@xterm/addon-fit', () => ({ FitAddon: class { fit() {} dispose() {} } }))
vi.mock('@xterm/addon-webgl', () => ({ WebglAddon: class { dispose() {} } }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      session: async () => { await sessionGate.wait; return detail.value },
      diff: async () => { diffCalls.n++; await diffGate.wait; return diffResult.value },
      notes: async () => [],
      signal: async (id: string, action: string) => { signals.value.push([id, action]) },
      eventsBefore: async (_id: string, before: number, limit: number) => {
        earlierCalls.value.push({ before, limit })
        return earlier.value
      },
    },
  }
})

/**
 * A Codex or OpenCode session Caprock started has nothing to read until the
 * first message is sent; then the importer links the agent's own session to
 * it. Neither moment is "not measured", which is what the page said.
 */
d('a spawned Codex or OpenCode session', () => {
  const spawned = (over: Partial<SessionDetail>) => {
    detail.value = {
      session_id: 'cap-1', cwd: '/r', project: 'p', model: '', status: 'active',
      started_at: Date.now(), last_event_at: Date.now(), git_branch: '',
      has_hooks: false, has_transcript: false, owned: true, agent: 'codex',
      files: [], events: [],
      stats: { session_id: 'cap-1', turns: 0, tool_calls: 0, files_touched: 0, cost_usd: 0, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0 },
      savings: { hit_rate: 0 },
      // Go's zero time: a session with no events has no activity yet.
      activity: { health: 'idle', phrase: 'idle', at: '0001-01-01T00:00:00Z' },
      ...over,
    } as unknown as SessionDetail
  }

  it('says it is waiting for the first message, not that it cannot measure', async () => {
    spawned({})
    render(<SessionScreen id="cap-1" tab="timeline" />)
    expect(await screen.findByText(/Codex writes nothing until the first message/)).toBeInTheDocument()
    expect(screen.queryByText(/does not measure it/)).not.toBeInTheDocument()
    // Not "739892d ago".
    expect(screen.queryByText(/\d{4,}d ago/)).not.toBeInTheDocument()
  })

  it('a Claude Code session it started, before its first hook, is waiting too (issue #1085)', async () => {
    spawned({ agent: 'claude' })
    render(<SessionScreen id="cap-1" tab="timeline" />)
    expect(await screen.findByText(/Claude Code writes nothing until the first message/)).toBeInTheDocument()
    expect(screen.queryByText(/does not measure it/)).not.toBeInTheDocument()
  })

  it('opens on the chat at phone width, and on the timeline on a desktop (WP-14)', async () => {
    spawned({})
    const mq = (matches: boolean) => (q: string) => ({ matches: matches && q.includes('max-width: 639px'), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList
    vi.stubGlobal('matchMedia', mq(true))
    const { unmount } = render(<SessionScreen id="cap-1" />)
    expect(await screen.findByRole('log', { name: 'Conversation' })).toBeInTheDocument()
    unmount()
    vi.stubGlobal('matchMedia', mq(false))
    render(<SessionScreen id="cap-1" />)
    expect(await screen.findByText(/Events ·/)).toBeInTheDocument()
    expect(screen.queryByRole('log', { name: 'Conversation' })).not.toBeInTheDocument()
    vi.unstubAllGlobals()
  })

  it('on a phone: Chat and Terminal lead the tabs, and a session it cannot type into says why', async () => {
    spawned({ agent: 'claude', owned: false, resume: { ok: true, command: 'claude --resume x' } })
    const mq = (q: string) => ({ matches: q.includes('max-width: 639px'), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList
    vi.stubGlobal('matchMedia', mq)
    render(<SessionScreen id="cap-1" />)
    expect(await screen.findByRole('log', { name: 'Conversation' })).toBeInTheDocument()
    const tabs = screen.getAllByRole('tab').map((t) => t.textContent)
    expect(tabs.slice(0, 2)).toEqual(['Chat', 'Terminal'])
    expect(screen.getByRole('tab', { name: 'Chat' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByText(/Started in a terminal outside Caprock/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Branch here to type' })).toBeInTheDocument()
    vi.unstubAllGlobals()
  })

  it('on a phone: one bar — title, state, views — and the rest behind the title (owner, 2026-10-14)', async () => {
    spawned({ agent: 'claude', description: 'Fix the login test', description_source: 'title', model: 'claude-opus-5-5' })
    const mq = (q: string) => ({ matches: q.includes('max-width: 639px'), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList
    vi.stubGlobal('matchMedia', mq)
    const { container } = render(<SessionScreen id="cap-1" />)
    expect(await screen.findByRole('log', { name: 'Conversation' })).toBeInTheDocument()
    const bar = container.querySelector('[data-phone-bar]')!
    expect(bar).toBeTruthy()
    expect(bar.textContent).toContain('Fix the login test')
    // The project, the ids and the model are not on screen until asked for.
    expect(screen.queryByRole('heading', { name: 'p' })).not.toBeInTheDocument()
    expect(screen.queryByText('cap-1')).not.toBeInTheDocument()
    // Over the chat: the first message starts below the bar.
    expect((screen.getByRole('log', { name: 'Conversation' }) as HTMLElement).style.paddingTop).toBe('80px')
    fireEvent.click(screen.getByRole('button', { name: /session details/ }))
    expect(screen.getByRole('heading', { name: 'p' })).toBeInTheDocument()
    expect(screen.getByText('claude-opus-5-5')).toBeInTheDocument()
    expect(screen.getByText('cap-1')).toBeInTheDocument()
    // The other views are one menu.
    fireEvent.click(screen.getByRole('tab', { name: 'Other views' }))
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'Timeline' }))
    expect(location.hash).toContain('tab=timeline')
    vi.unstubAllGlobals()
  })

  it('on a phone: End on a session Caprock started, one confirm, then the polite stop, end (owner, 2026-10-15)', async () => {
    signals.value = []
    spawned({ agent: 'claude', description: 'Fix the login test', description_source: 'title' })
    const mq = (q: string) => ({ matches: q.includes('max-width: 639px'), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList
    vi.stubGlobal('matchMedia', mq)
    render(<SessionScreen id="cap-1" />)
    fireEvent.click(await screen.findByRole('button', { name: 'End Fix the login test' }))
    const sheet = screen.getByRole('alertdialog', { name: 'End the session' })
    expect(sheet).toHaveTextContent('End Fix the login test?')
    expect(sheet).toHaveTextContent('The conversation is saved and can be continued.')
    fireEvent.click(screen.getByRole('button', { name: 'Keep it' }))
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    expect(signals.value).toEqual([])
    fireEvent.click(screen.getByRole('button', { name: 'End Fix the login test' }))
    fireEvent.click(screen.getByRole('button', { name: 'End session' }))
    await waitFor(() => expect(signals.value).toEqual([['cap-1', 'end']]))
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument())
    vi.unstubAllGlobals()
  })

  it('on a phone: no End on a session started outside Caprock (rule 7) — the sheet says why — nor on an ended one', async () => {
    const mq = (q: string) => ({ matches: q.includes('max-width: 639px'), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList
    vi.stubGlobal('matchMedia', mq)
    signals.value = []
    spawned({ agent: 'claude', owned: false })
    const { container, unmount } = render(<SessionScreen id="cap-1" />)
    await screen.findByRole('log', { name: 'Conversation' })
    expect(container.querySelector('[data-phone-end]')).toBeNull()
    // Never silently unavailable (owner, 2026-10-16): the sheet's first line.
    fireEvent.click(screen.getByRole('button', { name: /session details/ }))
    expect(container.querySelector('[data-phone-end-why]')).toHaveTextContent('Started in your own terminal — Caprock never stops it (rule 7).')
    expect(screen.queryByRole('button', { name: /^End/ })).not.toBeInTheDocument()
    expect(signals.value).toEqual([])
    unmount()
    spawned({ agent: 'claude', status: 'ended' })
    const again = render(<SessionScreen id="cap-1" />)
    await screen.findByRole('log', { name: 'Conversation' })
    expect(again.container.querySelector('[data-phone-end]')).toBeNull()
    vi.unstubAllGlobals()
  })

  it('on a phone: off the chat the bar stays at the top while the page scrolls', async () => {
    spawned({ agent: 'claude' })
    const mq = (q: string) => ({ matches: q.includes('max-width: 639px'), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList
    vi.stubGlobal('matchMedia', mq)
    const { container } = render(<SessionScreen id="cap-1" tab="timeline" />)
    await screen.findByText(/Events ·/)
    const bar = container.querySelector<HTMLElement>('[data-phone-bar]')!
    expect(bar.hasAttribute('data-sticky')).toBe(true)
    expect(bar.className).toContain('sticky')
    expect(bar.className).toContain('top-[var(--top-chrome)]')
    vi.unstubAllGlobals()
  })

  it("names the agent's own id once linked", async () => {
    spawned({ agent: 'opencode', native_id: 'ses_abc' })
    render(<SessionScreen id="cap-1" tab="timeline" />)
    expect(await screen.findByText('OpenCode ses_abc')).toBeInTheDocument()
    expect(screen.getByText(/linked to OpenCode/)).toBeInTheDocument()
  })
})

const base: Event = { id: 1, ts: '2026-08-18T12:00:00Z', session_id: 's', source: 'hook', kind: 'tool.pre', payload: {} }

d('event describe', () => {
  it('renders each kind as one readable line', () => {
    expect(describe({ ...base, tool: 'Bash', payload: { tool_input: { command: 'go test ./...\nsecond' } } }, { tool_input: { command: 'go test ./...\nsecond' } })).toBe('Bash  go test ./...')
    expect(describe({ ...base, kind: 'tool.post', tool: 'Bash' }, { is_error: true, tool_response: 'boom' })).toBe('Bash failed  boom')
    expect(describe({ ...base, kind: 'turn.user' }, { prompt: 'add healthz' })).toBe('you: add healthz')
    expect(describe({ ...base, kind: 'turn.assistant', model: 'claude-opus-5' }, { text: '', tools: ['Edit', 'Bash'] })).toBe('→ Edit, Bash')
    expect(describe({ ...base, kind: 'agent.stop' }, { stop_reason: 'end_turn' })).toBe('turn ended (end_turn)')
    expect(describe({ ...base, kind: 'agent.stop', agent_id: 'a1' }, {})).toBe('subagent a1 stopped')
    expect(describe({ ...base, kind: 'context.compact' }, { trigger: 'auto' })).toBe('context compaction (auto)')
    expect(describe({ ...base, kind: 'weird.new' }, {})).toBe('weird.new')
    // Codex: the command an exec script ran, and a call its turn cut off.
    const exec = { tool_input: { command: "const r = await tools.exec_command({cmd:\"git status --short\",\"workdir\":\"/p\",\"max_output_tokens\":500});text(r.output)\n" } }
    expect(describe({ ...base, tool: 'exec', payload: exec }, exec)).toBe('exec  git status --short')
    expect(describe({ ...base, kind: 'tool.post', tool: 'exec' }, { interrupted: true, tool_response: '' })).toBe('exec interrupted')
  })
})

d('SessionCard', () => {
  it('shows narration, badge, plan and numbers', () => {
    const s: SessionSummary = {
      session_id: 'abcdef12-3456', cwd: '/x/proj', project: 'proj', model: 'claude-opus-5', started_at: 0, last_event_at: Date.now(), status: 'active',
      transcript_path: '', has_hooks: true, has_transcript: true, git_branch: 'main', version: '2.1', owned: false,
      stats: { session_id: 'abcdef12-3456', turns: 3, tool_calls: 7, files_touched: 2, tokens_in: 100, tokens_out: 50, cache_read: 1000, cache_write: 200, cost_usd: 0.1234 },
      activity: { phrase: 'editing main.go — 2nd attempt', tool: 'Edit', at: new Date().toISOString(), health: 'working', plan: { done: 1, total: 4, next: 'Run tests' }, repeats: 2 },
      savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0.77, cut_pct: 60 },
      context: { tokens: 1300, window: 1_000_000, pct: 0.13, next_call_usd: 0.00065 },
    }
    render(<SessionCard s={s} now={Date.now()} />)
    expect(screen.getByText('editing main.go — 2nd attempt')).toBeInTheDocument()
    expect(screen.getByText('working')).toBeInTheDocument()
    expect(screen.getByText('1/4')).toBeInTheDocument()
    expect(screen.getByText('$0.12')).toBeInTheDocument()
    expect(screen.getByText('77% cache hit')).toBeInTheDocument()
    expect(screen.getByText('proj')).toBeInTheDocument()
  })
})

/**
 * A model with no published price (Claude Code on Kimi) leaves its turns'
 * cost unknown. The stored total sums only what was priced, and printed alone
 * it read "$0.00": that the work was free.
 */
d('Cost tile on an unpriced model', () => {
  const kimi = (stats: Partial<SessionDetail['stats']>, events: Event[] = []) => {
    detail.value = {
      session_id: 'cap-1', cwd: '/r', project: 'p', model: 'kimi-k3', status: 'ended',
      started_at: Date.now() - 60_000, last_event_at: Date.now(), git_branch: '',
      has_hooks: true, has_transcript: true, owned: false, agent: 'claude',
      files: [], events,
      stats: { session_id: 'cap-1', turns: 2, tool_calls: 0, files_touched: 0, cost_usd: 0, tokens_in: 30, tokens_out: 10, cache_read: 0, cache_write: 0, ...stats },
      savings: { hit_rate: 0 },
      activity: { health: 'idle', phrase: 'idle', at: new Date().toISOString() },
    } as unknown as SessionDetail
  }
  const turn = (id: number, cost?: number): Event => ({
    id, ts: new Date().toISOString(), session_id: 'cap-1', source: 'transcript', kind: 'turn.assistant',
    tokens: { in: 10, out: 5, cache_read: 0, cache_write: 0 }, ...(cost === undefined ? {} : { cost_usd: cost }), payload: {},
  } as unknown as Event)

  it('every turn unpriced: a dash and "price unknown", never $0.00', async () => {
    kimi({ unpriced_turns: 2 }, [turn(1), turn(2)])
    render(<SessionScreen id="cap-1" tab="timeline" />)
    const tile = (await screen.findByText('price unknown · kimi-k3')).closest('[data-stat="session-cost"]') as HTMLElement
    expect(tile).toHaveTextContent('—')
    expect(tile).not.toHaveTextContent('$0.00')
    expect(screen.getByText('price unknown · kimi-k3').getAttribute('title')).toMatch(/kimi-k3 has no published price/)
    expect(screen.getByText('2 turns · price unknown')).toBeInTheDocument()
    expect(screen.queryByText(/priced turns · \$0\.00/)).not.toBeInTheDocument()
  })

  it('some turns unpriced: the priced sum, and how many were left out', async () => {
    kimi({ cost_usd: 1.25, unpriced_turns: 1 }, [turn(1, 1.25), turn(2)])
    render(<SessionScreen id="cap-1" tab="timeline" />)
    const tile = (await screen.findByText('kimi-k3 · + 1 unpriced turn')).closest('[data-stat="session-cost"]') as HTMLElement
    expect(tile).toHaveTextContent('$1.25')
    expect(screen.getByText('1 priced turn · $1.25 · + 1 unpriced')).toBeInTheDocument()
  })

  it('the Now card says the same', () => {
    kimi({ unpriced_turns: 4 })
    render(<SessionCard s={detail.value as unknown as SessionSummary} now={Date.now()} />)
    const tile = screen.getByText('price unknown · kimi-k3').closest('[data-stat="session-cost"]') as HTMLElement
    expect(tile).toHaveTextContent('—')
    expect(tile).not.toHaveTextContent('$0.00')
  })
})


/**
 * "Live diff" and "Files" were two tabs answering one question between them —
 * what did this session change — so a reader had to visit both and hold the
 * two lists in their head. They are one tab now, and it behaves the way a diff
 * is expected to: every file expands independently, so two changes can be
 * compared side by side.
 */
d('Changes tab', () => {
  const file = (path: string, over: Partial<DiffResult['files'][number]> = {}) => ({
    path, status: 'modified', additions: 2, deletions: 1, patch: `@@ -1 +1 @@\n+in ${path}`, ...over,
  })

  const setup = (files: string[] = ['a.ts', 'b.ts']) => {
    diffResult.value = { root: '/r', branch: 'feature', base: 'since master', stat: '', files: files.map((f) => file(f)) } as DiffResult
    detail.value = {
      session_id: 's', cwd: '/r', project: 'p', model: 'claude-opus-5', status: 'active',
      started_at: 0, last_event_at: Date.now(), git_branch: 'feature',
      has_hooks: true, has_transcript: true, owned: false,
      files: [], events: [],
      stats: {
        session_id: 's', turns: 1, tool_calls: 0, files_touched: 0, cost_usd: 0,
        tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0,
      },
      savings: { hit_rate: 0 },
      activity: { health: 'working', phrase: 'working', at: Date.now() },
    } as unknown as SessionDetail
  }

  it('opens each file independently, so two diffs can be read at once', async () => {
    setup()
    render(<SessionScreen id="s" tab="changes" />)
    const first = await screen.findByText('a.ts')
    const second = await screen.findByText('b.ts')

    first.click()
    await waitFor(() => expect(screen.getByText(/in a\.ts/)).toBeInTheDocument())
    second.click()
    await waitFor(() => expect(screen.getByText(/in b\.ts/)).toBeInTheDocument())
    // The first must still be open: an accordion that closes one to open the
    // other is exactly what makes comparing two changes impossible.
    expect(screen.getByText(/in a\.ts/)).toBeInTheDocument()
  })

  it('expands and collapses everything at once', async () => {
    setup()
    render(<SessionScreen id="s" tab="changes" />)
    const expand = await screen.findByText('expand all')
    expand.click()
    await waitFor(() => expect(screen.getByText(/in a\.ts/)).toBeInTheDocument())
    expect(screen.getByText(/in b\.ts/)).toBeInTheDocument()
    screen.getByText('collapse all').click()
    await waitFor(() => expect(screen.queryByText(/in a\.ts/)).not.toBeInTheDocument())
  })

  // Links to the old tabs are in people's history and in this repo's own docs.
  it('keeps old ?tab=diff and ?tab=files links working', async () => {
    setup(['a.ts'])
    const { unmount } = render(<SessionScreen id="s" tab="diff" />)
    expect(await screen.findByText('a.ts')).toBeInTheDocument()
    unmount()
    render(<SessionScreen id="s" tab="files" />)
    expect(await screen.findByText('a.ts')).toBeInTheDocument()
  })

  // A new event asks for the diff again, and the list stays on screen while it
  // does. It used to blank to a loading state and come back as new rows, so a click
  // on a row or on "expand all" in that moment landed on a row already gone.
  // Opening the tab over the kept copy of the session (lib/swr.ts) is the
  // same change, once: the fresh copy has a newer last event.
  it('keeps the same rows on screen when a new event asks for the diff again', async () => {
    setup(['a.ts'])
    writeCache('session:s', { ...detail.value, last_event_at: detail.value.last_event_at - 60_000, events: [], files: [] })
    diffCalls.n = 0
    let answer = () => {}
    sessionGate.wait = new Promise<void>((r) => { answer = r })
    try {
      render(<SessionScreen id="s" tab="changes" />)
      // The kept copy is on screen, and so is its diff…
      const row = await screen.findByText('a.ts')
      // …when the fresh copy, with a newer last event, lands, and the diff
      // is asked again and takes its time.
      let diffAnswer = () => {}
      diffGate.wait = new Promise<void>((r) => { diffAnswer = r })
      answer()
      await waitFor(() => expect(diffCalls.n).toBe(2))
      expect(screen.queryByRole('status', { name: 'Loading the changes' })).not.toBeInTheDocument()
      expect(row).toBeInTheDocument()
      diffAnswer()
      await waitFor(() => expect(screen.getByText('1 files')).toBeInTheDocument())
      expect(row).toBeInTheDocument()
    } finally {
      sessionGate.wait = undefined
      diffGate.wait = undefined
    }
  })
})

/**
 * A paired tablet reads Caprock and does not control it (ADR-029): the daemon
 * refuses pause, kill and the terminal socket from it, so the screen does not
 * offer them. On the machine itself — no device token — nothing changes.
 */
d('Session controls on a paired device', () => {
  const owned = () => {
    diffResult.value = { root: '/r', branch: 'b', stat: '', files: [] } as DiffResult
    detail.value = {
      session_id: 's', cwd: '/r', project: 'p', model: 'claude-opus-5', status: 'active',
      started_at: 0, last_event_at: Date.now(), has_hooks: true, has_transcript: true, owned: true,
      files: [], events: [],
      stats: { session_id: 's', turns: 1, tool_calls: 0, files_touched: 0, cost_usd: 0, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0 },
      savings: { hit_rate: 0 },
      activity: { health: 'working', phrase: 'working', at: Date.now() },
    } as unknown as SessionDetail
  }

  it('offers pause, kill and the terminal on the machine itself', async () => {
    localStorage.removeItem('caprock.device.token')
    owned()
    render(<SessionScreen id="s" />)
    expect(await screen.findByText('kill')).toBeInTheDocument()
    expect(screen.getByText('pause')).toBeInTheDocument()
    expect(screen.getByText('Terminal')).toBeInTheDocument()
  })

  it('offers none of them on a paired device', async () => {
    localStorage.setItem('caprock.device.token', 'tok')
    try {
      owned()
      render(<SessionScreen id="s" tab="terminal" />)
      expect(await screen.findByText('Timeline')).toBeInTheDocument()
      expect(screen.queryByText('kill')).not.toBeInTheDocument()
      expect(screen.queryByText('pause')).not.toBeInTheDocument()
      expect(screen.queryByText('Terminal')).not.toBeInTheDocument()
    } finally {
      localStorage.removeItem('caprock.device.token')
    }
  })
})


/**
 * The timeline reads newest-first, like every other list in Caprock. It was
 * the only screen ordered the other way, so the same glance meant two
 * different things on two screens.
 */
d('Timeline order and history', () => {
  const ev = (id: number, prompt: string): Event => ({
    id, ts: new Date(1_800_000_000_000 + id * 1000).toISOString(),
    session_id: 's', source: 'hook', kind: 'turn.user', payload: { prompt },
  })

  const setup = (events: Event[]) => {
    earlierCalls.value = []
    diffResult.value = { root: '/r', branch: 'b', stat: '', files: [] } as DiffResult
    detail.value = {
      session_id: 's', cwd: '/r', project: 'p', model: 'claude-opus-5', status: 'active',
      started_at: 0, last_event_at: Date.now(), has_hooks: true, has_transcript: true, owned: false,
      files: [], events,
      stats: { session_id: 's', turns: 1, tool_calls: 0, files_touched: 0, cost_usd: 0, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0 },
      savings: { hit_rate: 0 },
      activity: { health: 'working', phrase: 'working', at: Date.now() },
    } as unknown as SessionDetail
  }

  it('puts the newest event at the top', async () => {
    setup([ev(1, 'oldest'), ev(2, 'middle'), ev(3, 'newest')])
    const { container } = render(<SessionScreen id="s" tab="timeline" />)
    await screen.findByText(/newest/)
    const text = container.textContent ?? ''
    expect(text.indexOf('newest')).toBeLessThan(text.indexOf('oldest'))
  })

  // A long session has thousands of events; rendering them all to reach the
  // one you came for is why this is a link and not a preloaded list.
  it('pages back from the oldest row held, not from the start of the session', async () => {
    setup([ev(500, 'held')])
    render(<SessionScreen id="s" tab="timeline" />)
    const link = await screen.findByText('load earlier events')
    earlier.value = [ev(499, 'older')]
    link.click()
    await waitFor(() => expect(screen.getByText(/older/)).toBeInTheDocument())
    // Asking from id 0 would refetch the wrong end of a long history and throw
    // nearly all of it away, which is what this replaced.
    expect(earlierCalls.value[0]?.before).toBe(500)
  })

  it('left open on a busy session it keeps TIMELINE_HELD events, and the cut ones a click away', async () => {
    setup([ev(1, 'first')])
    const { container } = render(<SessionScreen id="s" tab="timeline" />)
    await screen.findByText(/first/)
    await act(async () => {
      for (let i = 2; i <= TIMELINE_HELD + 300; i++) live.handle({ type: 'event', data: ev(i, `e${i}`) })
      await new Promise((r) => setTimeout(r, 80))
    })
    await waitFor(() => expect(screen.getByText(/Events · \d+ shown/).textContent).toContain(`${TIMELINE_HELD} shown`))
    expect(container.textContent).not.toContain('first')
    expect(screen.getByText('load earlier events')).toBeInTheDocument()
  }, 20_000)

  // It used to start over on every answer to the detail, so each refetch threw
  // away the rows the socket had brought and the pages the reader went back for.
  it('keeps live rows and earlier pages across a refetch, and adds what the socket missed', async () => {
    setup([ev(500, 'held')])
    render(<SessionScreen id="s" tab="timeline" />)
    const link = await screen.findByText('load earlier events')
    earlier.value = [ev(499, 'older')]
    link.click()
    await screen.findByText(/older/)
    await act(async () => { live.handle({ type: 'event', data: ev(501, 'arrived live') }) })
    await screen.findByText(/arrived live/)
    // The daemon's next answer: a new object, with an event the socket never sent.
    setup([ev(500, 'held'), ev(501, 'arrived live'), ev(502, 'missed by the socket')])
    // Not the answer shared from a moment ago (lib/refresh SHARE_MS): a new one.
    clearShared()
    // A status frame takes the live tick at once: the detail is asked again.
    await act(async () => { live.handle({ type: 'status', data: { session_id: 's', kind: 'submit', at: 1 } }) })
    await screen.findByText(/missed by the socket/)
    expect(screen.getByText(/older/)).toBeInTheDocument()
    expect(screen.getAllByText(/arrived live/)).toHaveLength(1)
    expect(screen.getByText(/Events · \d+ shown/).textContent).toContain('4 shown')
  })

  it('says when there is nothing older left', async () => {
    setup([ev(1, 'only')])
    render(<SessionScreen id="s" tab="timeline" />)
    const link = await screen.findByText('load earlier events')
    earlier.value = []
    link.click()
    await waitFor(() => expect(screen.getByText('start of session')).toBeInTheDocument())
  })
})

/**
 * The kinds a /clear and an Escape produce. Without a case each they rendered
 * as the raw kind string — `context.clear` — in the middle of a timeline of
 * sentences.
 */
d('the events that do not end a session', () => {
  const base = { id: 1, ts: '2026-08-20T10:00:00.000Z', session_id: 's1', source: 'hook' as const, payload: {} }
  it('describes a /clear as itself rather than as a compaction', () => {
    const line = describe({ ...base, kind: 'context.clear' }, {})
    expect(line).toContain('cleared')
    expect(line).not.toContain('compaction')
    expect(line).not.toBe('context.clear')
  })
  it('describes Escape at the prompt', () => {
    const line = describe({ ...base, kind: 'session.continue' }, { reason: 'prompt_input_exit' })
    expect(line).toContain('prompt_input_exit')
    expect(line).not.toBe('session.continue')
  })
})

/**
 * The context caption carries the price of the next call, because a full
 * context does not merely sit near a limit — it charges for itself on every
 * call, and the marginal figure is the only one that says so.
 */
// `describe` in this file is the app's own function, imported from ./Session;
// vitest's is aliased to `d` at the top.
d('SessionCard context tax', () => {
  it('shows what the next call costs at the current context', () => {
    const s = {
      session_id: 'abcdef12-3456',
      project: 'caprock',
      status: 'active',
      model: 'claude-opus-5',
      last_event_at: Date.now(),
      stats: { session_id: 'abcdef12-3456', turns: 3, tool_calls: 7, files_touched: 2, tokens_in: 100, tokens_out: 50, cache_read: 1000, cache_write: 200, cost_usd: 0.12 },
      activity: { phrase: 'running tests', tool: 'Bash', at: new Date().toISOString(), health: 'working' },
      savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0.9, cut_pct: 60 },
      context: { tokens: 382_620, window: 1_000_000, pct: 38.26, next_call_usd: 0.19 },
    } as never
    render(<SessionCard s={s} now={Date.now()} />)
    expect(screen.getByText(/\$0\.19\/call/)).toBeInTheDocument()
  })

  it('keeps the reason a context is absent, rather than printing a price for it', () => {
    const s = {
      session_id: 'abcdef12-3456',
      project: 'caprock',
      status: 'active',
      last_event_at: Date.now(),
      stats: { session_id: 'abcdef12-3456', turns: 0, tool_calls: 0, files_touched: 0, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0, cost_usd: 0 },
      activity: { phrase: 'starting', tool: '', at: new Date().toISOString(), health: 'idle' },
      savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
      context_note: 'unknown model',
    } as never
    render(<SessionCard s={s} now={Date.now()} />)
    expect(screen.getByText('unknown model')).toBeInTheDocument()
    expect(screen.queryByText(/\/call/)).not.toBeInTheDocument()
  })

  // Cursor's newer builds keep a share of the window and no tokens: the
  // card shows the share and says what is missing, never "0 / 0".
  it('shows a share-only reading with the sentence in place of the sizes', () => {
    const s = {
      session_id: 'c0ffee00-0001',
      project: 'caprock',
      status: 'active',
      agent: 'cursor',
      model: 'composer-1',
      last_event_at: Date.now(),
      stats: { session_id: 'c0ffee00-0001', turns: 3, tool_calls: 7, files_touched: 2, tokens_in: 100, tokens_out: 50, cache_read: 0, cache_write: 0, cost_usd: 0.12 },
      activity: { phrase: 'done', tool: '', at: new Date().toISOString(), health: 'idle' },
      savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
      context: { tokens: 0, window: 0, pct: 42.6, next_call_usd: 0 },
      context_note: "Cursor doesn't save this chat's context in tokens on this computer",
    } as never
    render(<SessionCard s={s} now={Date.now()} />)
    expect(screen.getByText("Cursor doesn't save this chat's context in tokens on this computer")).toBeInTheDocument()
    expect(screen.getAllByText(/^42%$/).length).toBeGreaterThan(0)
  })
})

// A cursor-agent chat: its tokens, cache and cost are the agent's to save,
// and a dash alone read as Caprock broken (owner, 2026-11-23).
d('SessionCard and the Session screen, for figures the agent does not save', () => {
  const TOK = "Cursor CLI doesn't save token counts on this computer"
  const COST = "Cursor CLI doesn't save what a chat costs on this computer"
  const said = (why: string) => `${why}, so there is nothing for Caprock to show.`
  const cli = {
    session_id: 'c11c11c1-0001', cwd: '/r', project: 'cursor-proj', status: 'active', agent: 'cursor', model: 'composer-2.5',
    started_at: 0, last_event_at: Date.now(), has_hooks: true, has_transcript: false, owned: true, files: [], events: [],
    stats: { session_id: 'c11c11c1-0001', turns: 2, tool_calls: 3, files_touched: 1, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0, cost_usd: 0 },
    activity: { phrase: 'done', tool: '', at: new Date().toISOString(), health: 'idle' },
    savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
    gaps: { tokens: TOK, cost: COST, cache: "Cursor CLI doesn't save cache reads or writes on this computer" },
  }

  it('marks the Now card\'s cost and tokens dashes', () => {
    render(<SessionCard s={cli as never} now={Date.now()} />)
    expect(screen.getByRole('button', { name: said(COST) })).toHaveAttribute('data-gap-mark')
    expect(screen.getByRole('button', { name: said(TOK) })).toHaveAttribute('data-gap-mark')
    expect(screen.queryByText('$0.00')).toBeNull()
  })

  it('marks the Session screen\'s cost, tokens and cache tiles', async () => {
    localStorage.clear()
    const { api } = await import('@/lib/api')
    const spy = vi.spyOn(api, 'session').mockResolvedValue(cli as unknown as SessionDetail)
    render(<SessionScreen id="c11c11c1-0001" tab="timeline" />)
    await waitFor(() => expect(screen.getByRole('button', { name: said(COST) })).toBeInTheDocument())
    expect(screen.getAllByRole('button', { name: said(TOK) }).length).toBeGreaterThan(0)
    expect(screen.getByRole('button', { name: said("Cursor CLI doesn't save cache reads or writes on this computer") })).toBeInTheDocument()
    spy.mockRestore()
  })
})

d('session page from the kept copy', () => {
  it('shows the last figures and the terminal at once, then the fresh ones', async () => {
    localStorage.clear()
    const kept = {
      session_id: 'k', cwd: '/r', project: 'kept-project', model: 'claude-opus-5', status: 'active',
      started_at: 0, last_event_at: 1, git_branch: 'main', has_hooks: true, has_transcript: true, owned: true,
      files: [], events: [],
      stats: { session_id: 'k', turns: 3, tool_calls: 0, files_touched: 0, cost_usd: 1.25, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0 },
      savings: { hit_rate: 0 },
      activity: { health: 'looping', phrase: 'looping on Bash', at: 1 },
    }
    localStorage.setItem('caprock-swr-v1:session:k', JSON.stringify({ data: kept, at: Date.now() - 3 * 60000 }))
    let release: (v: SessionDetail) => void = () => {}
    const pending = new Promise<SessionDetail>((r) => { release = r })
    const { api } = await import('@/lib/api')
    const spy = vi.spyOn(api, 'session').mockImplementation(() => pending)
    render(<SessionScreen id="k" tab="terminal" />)
    // Before any answer: the kept figures, marked, and the terminal mounted.
    expect(screen.getByText('kept-project')).toBeInTheDocument()
    expect(screen.getByText('$1.25')).toBeInTheDocument()
    expect(screen.getByText(/updated 3 min ago · refreshing/)).toBeInTheDocument()
    expect(document.querySelector('[data-term-host]')).not.toBeNull()
    // Nothing about now comes from the copy.
    expect(screen.queryByText('looping on Bash')).toBeNull()
    release({ ...kept, stats: { ...kept.stats, cost_usd: 2.5 }, activity: { health: 'working', phrase: 'editing a file', at: Date.now() } } as unknown as SessionDetail)
    await waitFor(() => expect(screen.getByText('$2.50')).toBeInTheDocument())
    expect(screen.queryByText(/refreshing/)).toBeNull()
    expect(screen.getByText('editing a file')).toBeInTheDocument()
    spy.mockRestore()
  })
})

d('the terminal before the figures', () => {
  it('connects at once on a first visit, and is not rebuilt when the detail lands', async () => {
    // Profiled 2026-10-04: the socket opened only after the session detail
    // arrived, and on a busy daemon that took 3.3 s — the keyboard was dead
    // for as long as the stats took.
    localStorage.clear()
    termsMade.n = 0
    // Terminal sockets only: the shared live socket (/v1/live) may or may not
    // (re)connect during this test depending on what ran before it.
    const sockets: string[] = []
    vi.stubGlobal('WebSocket', class {
      static OPEN = 1
      readyState = 0
      binaryType = ''
      constructor(url: string) { if (url.includes('/term')) sockets.push(url) }
      send() {}
      close() {}
    })
    let release: (v: SessionDetail) => void = () => {}
    const pending = new Promise<SessionDetail>((r) => { release = r })
    const { api } = await import('@/lib/api')
    const spy = vi.spyOn(api, 'session').mockImplementation(() => pending)
    try {
      render(<SessionScreen id="first" tab="terminal" />)
      expect(sockets).toHaveLength(1)
      expect(sockets[0]).toContain('/v1/agents/first/term')
      release({
        session_id: 'first', cwd: '/r', project: 'fresh-project', model: 'claude-opus-5', status: 'active',
        started_at: 0, last_event_at: 1, has_hooks: true, has_transcript: true, owned: true, files: [], events: [],
        stats: { session_id: 'first', turns: 0, tool_calls: 0, files_touched: 0, cost_usd: 0, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0 },
        savings: { hit_rate: 0 }, activity: { health: 'working', phrase: '', at: 1 }, prs: [],
      } as unknown as SessionDetail)
      await waitFor(() => expect(screen.getByText('fresh-project')).toBeInTheDocument())
      // The same terminal and the same socket: nothing was torn down.
      expect(termsMade.n).toBe(1)
      expect(sockets).toHaveLength(1)
    } finally {
      spy.mockRestore()
      vi.unstubAllGlobals()
    }
  })
})
