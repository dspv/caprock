/**
 * Now — what a stranger sees in the first five minutes.
 *
 * Three of these pin first-contact defects rather than features:
 *
 *  - Before any session exists the API answers with Go zero values, so the
 *    first screen was a $0.00 hero, three zeroes, and — worst — a *warn*-toned
 *    "Cache hit 0%", because the fault threshold (< 90%) is true of a zero.
 *    The only coloured thing on a new user's first screen was a warning about
 *    a cache that had never been used.
 *  - A model missing from the pricing table leaves cost NULL, which every
 *    aggregate flattened to 0 — tokens of an unpriced model rendered as a
 *    confident "$0.00", indistinguishable from free (rule 6).
 *  - A dead transcript tailer was a log line nobody reads: the daemon looked
 *    healthy while capturing nothing, and this screen told the user to start
 *    `claude` and wait for sessions that could never arrive.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { NowScreen } from './Now'
import { AppActionsContext } from '@/lib/setup'
import { api, type SessionSummary, type Status, type Summary, type Trends } from '@/lib/api'

const state = vi.hoisted(() => ({
  status: {} as Partial<Status>,
  summary: undefined as Partial<Summary> | undefined,
  trends: undefined as Trends | undefined,
  /** Every agent the trends were asked for. */
  trendCalls: [] as unknown[],
  sessions: [] as SessionSummary[],
  /** What the server holds, when it is more than it sent. */
  sessionTotal: undefined as number | undefined,
  spawned: [] as unknown[],
  /** Every (activeOnly, search, limit) the screen asked the list for. */
  listCalls: [] as unknown[][],
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      status: async () => state.status as Status,
      summary: async () => state.summary as Summary,
      trends: async (agent?: string) => {
        state.trendCalls.push(agent)
        if (!state.trends) throw new Error('no trends')
        return state.trends
      },
      sessions: async () => state.sessions,
      // The screen asks for the list with its total, so the cap can be stated
      // rather than hidden; the mock answers in the same shape.
      sessionsWithTotal: async (...args: unknown[]) => {
        state.listCalls.push(args)
        return { items: state.sessions, total: state.sessionTotal ?? state.sessions.length }
      },
      session: async (id: string) => {
        const s = state.sessions.find((x) => x.session_id === id)
        if (!s) throw new Error('not found')
        return { ...s, files: [], events: [] }
      },
      spawn: async (req: unknown) => { state.spawned.push(req); return { session_id: 'chat-1', cwd: '/data/chats/x' } },
    },
  }
})

/** A summary as the daemon answers it on a machine that has captured nothing. */
function emptySummary(over: Partial<Summary> = {}): Partial<Summary> {
  return {
    range: 'today', from_ms: 0, sessions: 0, active_sessions: 0, turns: 0, tool_calls: 0,
    tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0, cost_usd: 0,
    models: [], projects: [], pricing_version: '2026-08-01', throttles: 0,
    savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
    burn: { window_min: 5, usd_per_hour: 0, tokens_per_min: 0, turns: 0 },
    ...over,
  }
}

afterEach(() => {
  state.status = {}
  state.summary = undefined
  state.trends = undefined
  state.trendCalls = []
  state.sessions = []
  vi.restoreAllMocks()
})

it('shows dashes rather than a wall of zeroes before anything is measured', async () => {
  state.summary = emptySummary()
  state.status = { claude_available: true, hooks: { settings_path: '', shim_path: '', installed: [], missing: [], shim_exists: true } }
  render(<NowScreen />)

  // The hero must not claim a measured $0.00 when nothing has been measured.
  await waitFor(() => expect(screen.getByText('Cost today')).toBeInTheDocument())
  const hero = screen.getByText('Cost today').parentElement!
  expect(hero.textContent).toContain('—')
  expect(hero.textContent).not.toContain('$0.00')
})

it('does not paint a warning onto a cache that has never been used', async () => {
  state.summary = emptySummary()
  state.status = { claude_available: true }
  render(<NowScreen />)

  await waitFor(() => expect(screen.getByText('Cache hit')).toBeInTheDocument())
  const tile = screen.getByText('Cache hit').parentElement!
  // 0% would be < 90% and so warn-toned; with nothing measured there is no
  // number and no fault light.
  expect(tile.textContent).toContain('—')
  expect(tile.querySelector('.text-warn')).toBeNull()
})

it('still shows a real zero once turns exist', async () => {
  // A genuinely free/zero-cost measured range must keep showing $0.00 — the fix
  // is "nothing measured", not "hide zeroes".
  state.summary = emptySummary({ turns: 3, cost_usd: 0 })
  state.status = { claude_available: true }
  render(<NowScreen />)

  await waitFor(() => expect(screen.getByText('Cost today')).toBeInTheDocument())
  expect(screen.getByText('Cost today').parentElement!.textContent).toContain('$0.00')
})

it('says which model it could not price instead of reporting it as free', async () => {
  state.summary = emptySummary({
    turns: 2, cost_usd: 0,
    unpriced: { turns: 2, tokens: 61_000, models: ['claude-opus-9-future'] },
  })
  state.status = { claude_available: true }
  render(<NowScreen />)

  await waitFor(() => expect(screen.getByText('Partial cost')).toBeInTheDocument())
  // Naming the model is the actionable half.
  expect(screen.getByText('claude-opus-9-future')).toBeInTheDocument()
  expect(screen.getByText(/tokens not priced/)).toBeInTheDocument()
})

it('reports a dead ingest instead of telling the user to wait forever', async () => {
  state.summary = emptySummary()
  state.status = {
    claude_available: true,
    ingest_error: 'mkdir /home/u/.claude: permission denied',
  }
  render(<NowScreen />)

  await waitFor(() => expect(screen.getByText('Ingest stopped')).toBeInTheDocument())
  expect(screen.getByText(/permission denied/)).toBeInTheDocument()
})

it('says older history is incomplete while the upgrade moves it in', async () => {
  state.summary = emptySummary()
  state.status = { claude_available: true, events_move: { moved: 250, total: 1000 } }
  render(<NowScreen />)

  await waitFor(() => expect(screen.getByText('Upgrading the database')).toBeInTheDocument())
  expect(screen.getByText('25%')).toBeInTheDocument()
  expect(document.querySelector('[data-copy-skipped]')).toBeNull()
})

it('warns beside the move that no safety copy was made', async () => {
  state.summary = emptySummary()
  state.status = {
    claude_available: true,
    events_move: { moved: 250, total: 1000 },
    upgrade_copy_skipped: { before: 73, at: 1, free_bytes: 1024 ** 3, need_bytes: 3 * 1024 ** 3 },
  }
  render(<NowScreen />)
  await waitFor(() => expect(document.querySelector('[data-copy-skipped]')).not.toBeNull())
  expect(screen.getByText(/1.0 GB free, 3.0 GB needed\. Older Caprock versions cannot open the upgraded database/)).toBeInTheDocument()
})

it('explains a machine with no agent instead of hiding the control that says so', async () => {
  state.summary = emptySummary()
  state.status = { claude_available: false }
  render(<NowScreen />)

  // The button used to be hidden entirely, which made the dialog that explains
  // why no agent can be started unreachable.
  const btn = await screen.findByRole('button', { name: /New session/ })
  expect(btn.textContent).toMatch(/no agent found/)
})

it('offers starting a session on a machine with Codex and no Claude Code', async () => {
  state.summary = emptySummary()
  state.status = { claude_available: false, codex_available: true }
  render(<NowScreen />)
  const btn = await screen.findByRole('button', { name: /New session/ })
  expect(btn.textContent).not.toMatch(/no agent found/)
})

it('puts the one control that starts something above the session list', async () => {
  state.summary = emptySummary()
  state.status = { claude_available: true }
  // Needs at least one session, or the grid renders nothing to be above.
  state.sessions = [sess({ session_id: 'a', status: 'active' })]
  const { container } = render(<NowScreen />)

  // A user who had moved onto Caprock as his main surface still could not find
  // this button: it sat at the very bottom in 11px grey, in a row with a
  // checkbox and a "refreshed 3s ago" timestamp. Position is the fix, so
  // position is what is asserted — it must come before the session rows in
  // document order, not merely exist somewhere on the page.
  const btn = await screen.findByRole('button', { name: /New session/ })
  const list = container.querySelector('[data-testid="session-grid"]')
  expect(list, 'session grid did not render').toBeTruthy()
  // Node.compareDocumentPosition: FOLLOWING means the list comes after the button.
  expect(btn.compareDocumentPosition(list!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

it('in the app, keeps the figures and leaves the session list to the sidebar', async () => {
  state.summary = emptySummary()
  state.status = { claude_available: true }
  state.sessions = [sess({ session_id: 'a', status: 'active' })]
  const { container } = render(<NowScreen inApp />)
  expect(await screen.findByText('Today')).toBeInTheDocument()
  await screen.findByRole('button', { name: /New session/ })
  expect(container.querySelector('[data-testid="session-grid"]')).toBeNull()
  expect(screen.queryByText('show ended sessions')).toBeNull()
})

it('starts a chat without asking where it should live', async () => {
  state.summary = emptySummary()
  state.status = { claude_available: true }
  state.spawned = []
  render(<NowScreen />)

  // Asking a question is not working on a repository, and demanding an
  // absolute path before answering one is a wall. The request must carry no
  // cwd at all — Caprock picks the directory — or this is just the old dialog
  // with a different label.
  const btn = await screen.findByRole('button', { name: /Quick chat/ })
  fireEvent.click(btn)
  await waitFor(() => expect(state.spawned).toHaveLength(1))
  const req = state.spawned[0] as { chat?: boolean; cwd?: string }
  expect(req.chat).toBe(true)
  expect(req.cwd).toBeUndefined()
})

it('in the app, starts the quick chat the sidebar starts', async () => {
  state.summary = emptySummary()
  state.status = { claude_available: true }
  state.spawned = []
  const quickChat = vi.fn()
  render(<AppActionsContext.Provider value={{ quickChat }}><NowScreen inApp /></AppActionsContext.Provider>)

  // The sidebar's Quick chat starts on the computer the last agent was started
  // on; Home's started on this one whatever the user worked on (a user's
  // report, 2026-12-23). In the app both are the one start.
  fireEvent.click(await screen.findByRole('button', { name: /Quick chat/ }))
  expect(quickChat).toHaveBeenCalledTimes(1)
  expect(state.spawned).toHaveLength(0)
})

it('offers no chat button when claude is missing', async () => {
  state.summary = emptySummary()
  state.status = { claude_available: false }
  render(<NowScreen />)

  // Unlike New session, this button carries no explanation of its own — it
  // spawns immediately — so showing it without a working binary would just
  // produce an error where a question was asked.
  await screen.findByRole('button', { name: /New session/ })
  expect(screen.queryByRole('button', { name: /Quick chat/ })).toBeNull()
})

/**
 * One busy session and one idle one is the ordinary shape of a working
 * machine, and it used to cost a screen of dead space: each state opened its
 * own three-column grid, so "Active · 1" claimed a row and left two thirds of
 * it empty, then "Idle · 1" did the same below.
 */
function sess(over: Partial<SessionSummary>): SessionSummary {
  return {
    session_id: 'a', project: 'demo', cwd: '/tmp/demo', model: 'claude-opus-5',
    started_at: 0, last_event_at: 0, status: 'active', agent: 'claude',
    activity: { phrase: 'working', tool: '', at: '', health: 'working', repeats: 1 },
    stats: {
      session_id: 'a', turns: 1, tool_calls: 1, files_touched: 0,
      tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0, cost_usd: 1,
    },
    savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0, cut_pct: 0 },
    ...over,
  } as SessionSummary
}

it('puts every session in one grid so a single active card does not reserve a row', async () => {
  state.summary = emptySummary({ sessions: 2 })
  state.status = { claude_available: true }
  state.sessions = [
    sess({ session_id: 'busy' }),
    sess({
      session_id: 'quiet',
      activity: { phrase: 'idle', tool: '', at: '', health: 'idle', repeats: 1 },
    }),
  ]
  render(<NowScreen />)

  const active = await screen.findByText(/Active · 1/)
  const idle = await screen.findByText(/Idle · 1/)

  // The rows must be siblings in one container. A grid per state is what put
  // an "Active · 1" heading on its own row with the next state below it, and
  // it is the thing this rejects — not any particular column count, which has
  // since gone to one on purpose.
  const cardOf = (label: HTMLElement) => label.parentElement!
  const parent = cardOf(active).parentElement!
  expect(cardOf(idle).parentElement).toBe(parent)
  expect(parent.className).toMatch(/\bgrid\b/)
})

it('says when the ended list is only part of what there is', async () => {
  // The list is capped at 200 server-side. Labelling the array it received —
  // "Ended · 200" — states a count of the page as though it were a count of
  // every ended session, directly below a lifetime strip saying otherwise.
  // Nothing on the screen said the list had been cut.
  state.summary = emptySummary({ sessions: 431 })
  state.status = { claude_available: true }
  state.sessions = [
    sess({ session_id: 'e1', status: 'ended', activity: { phrase: 'done', tool: '', at: '', health: 'idle', repeats: 1 } }),
    sess({ session_id: 'e2', status: 'ended', activity: { phrase: 'done', tool: '', at: '', health: 'idle', repeats: 1 } }),
  ]
  state.sessionTotal = 431
  render(<NowScreen />)

  const show = await screen.findByLabelText(/show ended sessions/i)
  fireEvent.click(show)

  expect(await screen.findByText(/Ended · 2 of 431/)).toBeTruthy()
})

it('states a plain count when the server sent everything it had', async () => {
  state.summary = emptySummary({ sessions: 2 })
  state.status = { claude_available: true }
  state.sessions = [
    sess({ session_id: 'e1', status: 'ended', activity: { phrase: 'done', tool: '', at: '', health: 'idle', repeats: 1 } }),
    sess({ session_id: 'e2', status: 'ended', activity: { phrase: 'done', tool: '', at: '', health: 'idle', repeats: 1 } }),
  ]
  state.sessionTotal = 2
  render(<NowScreen />)

  fireEvent.click(await screen.findByLabelText(/show ended sessions/i))
  expect(await screen.findByText(/Ended · 2$/)).toBeTruthy()
})

// FB-035/036: an ended card says when it ended — not "waiting for you" — and
// whether it can go on, without a trip to the detail screen.
it('shows an ended card as ended, with continue or the reason it cannot', async () => {
  state.summary = emptySummary({ sessions: 2 })
  state.status = { claude_available: true }
  state.sessions = [
    sess({ session_id: 'ok1', status: 'ended', last_event_at: Date.now() - 3_600_000, resume: { ok: true, command: 'claude --resume ok1' },
      activity: { phrase: 'waiting for you', tool: '', at: '', health: 'idle', repeats: 1 } }),
    sess({ session_id: 'gone', status: 'ended', last_event_at: Date.now() - 3_600_000, resume: { ok: false, reason: 'Claude Code has deleted its transcript' },
      activity: { phrase: 'waiting for you', tool: '', at: '', health: 'idle', repeats: 1 } }),
  ]
  render(<NowScreen />)
  fireEvent.click(await screen.findByLabelText(/show ended sessions/i))

  const button = await screen.findByRole('button', { name: 'continue' })
  expect(screen.queryByText('waiting for you')).toBeNull()
  expect(screen.getByText('can’t continue').getAttribute('title')).toMatch(/deleted/)
  fireEvent.click(button)
  await waitFor(() => expect(state.spawned).toContainEqual(expect.objectContaining({ resume: 'ok1', fork: false })))
})

// After Vova's machine restarted, four ended cards all read "ended 29 Sep
// 18:26": the shutdown closed them at one minute and the card showed that.
// The card says when the session was worked in (FB-037).
it('dates an ended card by when it was worked in, not when it was closed', async () => {
  state.summary = emptySummary({ sessions: 1 })
  state.status = { claude_available: true }
  const worked = new Date(2026, 8, 29, 16, 40).getTime()
  const restart = new Date(2026, 8, 29, 18, 26).getTime()
  state.sessions = [
    sess({ session_id: 'w1', status: 'ended', started_at: new Date(2026, 8, 29, 14, 2).getTime(),
      worked_at: worked, last_event_at: restart,
      activity: { phrase: 'done', tool: '', at: '', health: 'idle', repeats: 1 } }),
  ]
  render(<NowScreen />)
  fireEvent.click(await screen.findByLabelText(/show ended sessions/i))
  const span = await screen.findByText(/14:02–16:40/)
  expect(span.textContent).not.toMatch(/18:26/)
  expect(span.getAttribute('title')).toMatch(/ended .*18:26/)
})

it('folds a /clear chain into one card that links the earlier part', async () => {
  state.summary = emptySummary({ sessions: 2 })
  state.status = { claude_available: true }
  state.sessions = [
    sess({ session_id: 'head', status: 'ended', description: 'after the clear', parent_session: 'tail',
      activity: { phrase: 'done', tool: '', at: '', health: 'idle', repeats: 1 } }),
    sess({ session_id: 'tail', status: 'ended', description: 'before the clear',
      activity: { phrase: 'done', tool: '', at: '', health: 'idle', repeats: 1 } }),
  ]
  render(<NowScreen />)
  fireEvent.click(await screen.findByLabelText(/show ended sessions/i))
  await screen.findByText(/continues an earlier session/)
  const earlier = screen.getByRole('button', { name: 'before the clear' })
  expect(earlier).toBeTruthy()
  fireEvent.click(earlier)
  expect(location.hash).toMatch(/tail/)
})

it('searches ended sessions on the server and pages past the first 200', async () => {
  state.summary = emptySummary({ sessions: 450 })
  state.status = { claude_available: true }
  state.sessions = [sess({ session_id: 'e1', status: 'ended', activity: { phrase: 'done', tool: '', at: '', health: 'idle', repeats: 1 } })]
  state.sessionTotal = 450
  state.listCalls = []
  render(<NowScreen />)
  fireEvent.click(await screen.findByLabelText(/show ended sessions/i))

  fireEvent.click(await screen.findByRole('button', { name: /show 200 more/ }))
  await waitFor(() => expect(state.listCalls).toContainEqual([false, '', 400, 'exclude']))

  fireEvent.change(screen.getByPlaceholderText(/find a session/), { target: { value: ' bigquery ' } })
  // Debounced, trimmed, and back to the first page for a new question.
  await waitFor(() => expect(state.listCalls).toContainEqual([false, 'bigquery', 200, 'exclude']))
})

it('names the sessions a restart cut off, each with continue, until dismissed', async () => {
  localStorage.clear()
  const stopped = Date.now() - 3600_000
  state.summary = emptySummary({ sessions: 2 })
  state.status = { claude_available: true, interrupted: { stopped_at: stopped, ids: ['cut', 'gone'] } }
  const ended = { status: 'ended' as const, resume: { ok: true, command: 'claude --resume cut' },
    activity: { phrase: 'done', tool: '', at: '', health: 'idle' as const, repeats: 1 } }
  state.sessions = [
    sess({ session_id: 'cut', project: 'sxope', description: 'Spanner queries', ...ended }),
  ]
  const { unmount } = render(<NowScreen />)
  // One of the two ids no longer exists; the banner counts what it can show.
  await screen.findByText(/A session was still running when Caprock last stopped/)
  expect(screen.getByText(/Spanner queries/)).toBeTruthy()
  expect(screen.getAllByRole('button', { name: 'continue' }).length).toBeGreaterThan(0)
  fireEvent.click(screen.getByRole('button', { name: 'dismiss' }))
  expect(screen.queryByText(/still running when Caprock last stopped/)).toBeNull()
  unmount()
  // Dismissed for this stop, on the next visit too.
  render(<NowScreen />)
  await screen.findByText(/Spanner queries/, undefined, { timeout: 200 }).catch(() => null)
  expect(screen.queryByText(/still running when Caprock last stopped/)).toBeNull()
})

/** Fourteen working days at $100 and 40 turns by this hour, and today. */
function steadyTrends(): Trends {
  const series = Array.from({ length: 14 }, (_, i) => ({
    day: `2026-10-${String(i + 1).padStart(2, '0')}`, cost_usd: 100, sessions: 4, turns: 40, tool_calls: 50,
    hit_rate: 0.98, burn_usd_per_hour: 12, active: true,
  }))
  series.push({ day: '2026-10-15', cost_usd: 0, sessions: 0, turns: 0, tool_calls: 0, hit_rate: 0.97, burn_usd_per_hour: 30, active: true })
  return { days: 14, cut_min: 600, series, burn: { median_usd_per_hour: 12, windows: 400, days: 14 } }
}

it('sets each Today figure against the viewer\'s own 14 days, by the same time of day', async () => {
  state.summary = emptySummary({
    turns: 40, sessions: 4, cost_usd: 138, active_sessions: 1, tool_calls: 9,
    burn: { window_min: 10, usd_per_hour: 24, tokens_per_min: 1000, turns: 3 },
    savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0.98, cut_pct: 80 },
  })
  state.trends = steadyTrends()
  render(<NowScreen />)
  await waitFor(() => expect(document.querySelector('[data-trend="cost"] [data-compare]')?.textContent).toBe('above usual +38%'))
  expect(document.querySelector('[data-trend="turns"] [data-compare]')?.textContent).toBe('usual')
  expect(document.querySelector('[data-trend="sessions"] [data-compare]')?.textContent).toBe('usual')
  // Burn now against the usual active window: $24/h against $12/h.
  expect(document.querySelector('[data-trend="burn"] [data-compare]')?.textContent).toBe('above usual 2.0×')
  // The hover names the basis.
  expect(document.querySelector('[data-trend="cost"] [data-compare]')?.getAttribute('title')).toContain('vs your 14-day median: $100.00 by 10:00')
  // Cache: the line, no word.
  expect(document.querySelector('[data-trend="cache"] svg')).not.toBeNull()
  expect(document.querySelector('[data-trend="cache"] [data-compare]')).toBeNull()
})

it('keeps the trend rows in place before the trends arrive, and asks through the agent filter', async () => {
  state.summary = emptySummary({ turns: 4, cost_usd: 3 })
  render(<NowScreen />)
  await waitFor(() => expect(state.trendCalls.length).toBeGreaterThan(0))
  expect(state.trendCalls[0]).toBe('all')
  // The word row exists, empty, so nothing moves when the answer lands.
  await waitFor(() => expect(document.querySelector('[data-trend="cost"] [data-compare]')).not.toBeNull())
  expect(document.querySelector('[data-trend="cost"] [data-compare]')?.textContent).toBe('')
})

// The owner, 2026-11-22: a stuck agent is seen without opening it (lib/stalled.ts).
it('on a phone, a running session whose turn got no reply says "no reply 2h" with an amber dot where its badge was', async () => {
  const mq = (q: string) => ({ matches: q.includes('max-width: 639px'), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList
  vi.stubGlobal('matchMedia', mq)
  state.summary = emptySummary({ sessions: 2 })
  state.status = { claude_available: true }
  const old = Date.now() - 2 * 3_600_000 - 60_000
  state.sessions = [
    sess({ session_id: 'stuck', project: 'alpha', owned: true, turn_open: true, last_event_at: old, activity: { phrase: '', tool: '', at: '', health: 'idle', repeats: 1 } }),
    sess({ session_id: 'quiet', project: 'beta', owned: true, last_event_at: old, activity: { phrase: '', tool: '', at: '', health: 'idle', repeats: 1 } }),
  ]
  render(<NowScreen />)
  const list = await screen.findByRole('region', { name: 'Running sessions' })
  const stuck = within(list).getByRole('link', { name: /alpha/ })
  const mark = stuck.querySelector('[data-stalled]')!
  expect(mark).toHaveTextContent('no reply 2h')
  expect(mark).toHaveAttribute('title', 'Your last message got no reply. Open it to send again.')
  expect(mark.querySelector('[data-stalled-dot]')!.className).toContain('bg-warn')
  expect(within(list).getByRole('link', { name: /beta/ }).querySelector('[data-stalled]')).toBeNull()
  vi.unstubAllGlobals()
})

it('on a phone, All sessions: End from a row Caprock started, one confirm, then the row stays, ended; a terminal’s own says why (rule 7)', async () => {
  const mq = (q: string) => ({ matches: q.includes('max-width: 639px'), media: q, addEventListener() {}, removeEventListener() {} }) as unknown as MediaQueryList
  vi.stubGlobal('matchMedia', mq)
  state.summary = emptySummary({ sessions: 2 })
  state.status = { claude_available: true }
  state.sessions = [
    sess({ session_id: 'mine', project: 'alpha', owned: true }),
    sess({ session_id: 'theirs', project: 'beta', owned: false }),
  ]
  const signal = vi.spyOn(api, 'signal').mockResolvedValue(undefined)
  render(<NowScreen />)
  const list = await screen.findByRole('region', { name: 'Running sessions' })
  fireEvent.click(within(list).getByRole('button', { name: 'More for beta' }))
  const why = screen.getByRole('menu', { name: 'More for beta' })
  expect(why).toHaveTextContent('Started in your own terminal — Caprock never stops it (rule 7).')
  expect(within(why).queryByRole('menuitem')).toBeNull()
  fireEvent.click(within(list).getByRole('button', { name: 'More for alpha' }))
  fireEvent.click(screen.getByRole('menuitem', { name: 'End session…' }))
  // The list then answers without it: it holds live sessions only.
  state.sessions = [state.sessions[1]!]
  fireEvent.click(screen.getByRole('button', { name: 'End session' }))
  await waitFor(() => expect(signal).toHaveBeenCalledWith('mine', 'end'))
  expect(signal).toHaveBeenCalledTimes(1)
  await waitFor(() => expect(within(list).getByRole('link', { name: /alpha/ })).toHaveTextContent(/ended/i))
  vi.unstubAllGlobals()
})
