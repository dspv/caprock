import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CompactionView, Event, SessionSummary, SubagentsNow, Summary } from '@/lib/api'

const now = Date.now()
const iso = (agoMs: number) => new Date(now - agoMs).toISOString()
const events: Event[] = [
  { id: 1, ts: iso(60_000), session_id: 's1', source: 'transcript', kind: 'turn.assistant', payload: {}, cost_usd: 0.04 },
  { id: 2, ts: iso(59_000), session_id: 's1', source: 'hook', kind: 'tool.pre', tool: 'Bash', payload: { tool_use_id: 'a', tool_input: { command: 'go test ./internal/...' } } },
  { id: 3, ts: iso(21_000), session_id: 's1', source: 'hook', kind: 'tool.post', tool: 'Bash', payload: { tool_use_id: 'a' } },
  { id: 4, ts: iso(20_000), session_id: 's1', source: 'transcript', kind: 'turn.assistant', payload: {}, cost_usd: 0.07 },
  { id: 5, ts: iso(4_000), session_id: 's1', source: 'hook', kind: 'tool.pre', tool: 'Edit', payload: { tool_use_id: 'b', tool_input: { file_path: '/w/internal/session.go' } } },
]

const h = vi.hoisted(() => ({
  subagents: { working: [], finished: 0 } as SubagentsNow,
  permission: null as unknown,
  mainAsked: [] as string[][],
  summaries: {} as Record<string, Summary>,
  summaryAsked: [] as string[],
  overlap: { window_minutes: 30, sessions: {} } as unknown,
  events: undefined as Event[] | undefined,
  compaction: { session_id: 's1', running: false, queued: false } as CompactionView,
  compacted: [] as string[],
  calls: [] as unknown[],
  subs: undefined as unknown,
  continued: [] as string[][],
  continueErr: null as Error | null,
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      subagents: async () => h.subagents,
      subagent: async (_id: string, agent: string) => ({
        agent_id: agent, state: 'working', asking: false, started_at: now - 60_000, last_at: now - 1_000, earlier: 0,
        calls: [{ id: 1, tool: 'Read', detail: 'a.go', started_at: now - 5_000, ended_at: now - 4_000 }],
        stats: { tool_calls: 1, turns: 1, tokens: { in: 0, out: 0, cache_read: 0, cache_write: 0 }, duration_ms: 60_000, by_tool: [] },
      }),
      todos: async () => ({ items: [], updated_at: 0 }),
      recentMainEvents: async (_id: string, kinds: string[]) => { h.mainAsked.push(kinds); return h.events ?? events },
      permission: async () => ({ permission: h.permission }),
      compaction: async () => h.compaction,
      compact: async (id: string) => { h.compacted.push(id); return { sent: true, queue: { session_id: id, messages: [], waiting: 'turn' } } },
      sessionCalls: async () => h.calls,
      subscriptions: async () => { if (!h.subs) throw new Error('no subscriptions'); return h.subs },
      continueOn: async (id: string, target: string) => {
        h.continued.push([id, target])
        if (h.continueErr) throw h.continueErr
        return { session_id: 'moved1', cwd: '/w', continued_from: id, target, from: 'default', how: 'copy', same_conversation: true, stopped_original: true, note: '' }
      },
      relayBrief: async (id: string) => ({ session_id: id, agent: 'claude', cwd: '/w', cwd_exists: true, prs: [], text: 'Carry on with the login bug.' }),
      overlap: async () => h.overlap,
      summary: async (range: string) => {
        h.summaryAsked.push(range)
        const s = h.summaries[range]
        if (!s) throw new Error('no summary')
        return s
      },
      diff: async () => ({ root: '/w', branch: 'main', stat: '', files: [{ path: 'internal/session.go', status: 'modified', additions: 12, deletions: 3 }] }),
    },
  }
})

vi.mock('@/lib/live', async (orig) => {
  const actual = await orig<typeof import('@/lib/live')>()
  return { ...actual, useLive: () => ({ ...actual.useLive(), conn: 'open' }), useLiveConn: () => 'open' }
})

import { Inspector } from './Inspector'
import { NOW_VIEW_KEY, resetNowViewForTest } from '@/lib/subagentTree'
import { resetSpendPrefsForTest, type SpendPrefs } from '@/lib/spendview'
import { ownLayout, resetPanelLayoutsForTest } from '@/lib/inspectorlayout'
import { LOOKS_KEY, getLooks, resetLooksForTest, setLook } from '@/lib/cockpitlooks'
import { ORDER_KEY, resetOrderForTest } from '@/lib/cockpitorder'
import { getSubagentFields, resetSubagentFieldsForTest, setSubagentFields } from '@/lib/subagentview'
import { SUBAGENT_LOOK_KEY, clockTime, resetSubagentLookForTest } from '@/lib/subagentfaces'

beforeEach(() => {
  // The clock stands at `now` in every test. The fixtures are stamped when
  // this file loads and the cockpit reads Date.now() as it draws, so a busy
  // runner that reached the subagent tests ten seconds in read "10m 10s"
  // where "10m 0Xs" was asked. Only Date is faked; timers stay real.
  vi.useFakeTimers({ toFake: ['Date'], now })
  localStorage.clear()
  resetSpendPrefsForTest()
  resetSubagentFieldsForTest()
  resetSubagentLookForTest()
  resetLooksForTest()
  resetOrderForTest()
  h.events = undefined
  h.compaction = { session_id: 's1', running: false, queued: false }
  h.compacted = []
  h.calls = []
  h.subs = undefined
  h.continued = []
  h.continueErr = null
  h.summaries = {}
  h.summaryAsked = []
})

afterEach(() => { vi.useRealTimers() })

/** Switch the spend details, open on the chart by default, to Numbers. */
function showNumbers() {
  const region = screen.getByRole('region', { name: 'Spend' })
  fireEvent.click(within(region).getByRole('button', { name: 'Numbers' }))
}

/** What the newest call cost, as the first figure's menu offers it. */
function lastCallOffered(): HTMLElement {
  const region = screen.getByRole('region', { name: 'Spend' })
  fireEvent.click(within(region).getAllByRole('button', { name: /Choose what this figure shows/ })[0]!)
  return within(region).getByRole('menuitemradio', { name: /Last call/ })
}

function agent(p: Partial<SessionSummary> = {}): SessionSummary {
  return {
    session_id: 's1', cwd: '/w', project: 'w', model: 'claude-opus-5-5', model_display: 'Opus 5.5', started_at: 0, last_event_at: now, status: 'active',
    transcript_path: '', has_hooks: true, has_transcript: true, git_branch: 'feat/x', version: '', owned: true, agent: 'claude', title: 'Fix the login bug',
    stats: { session_id: 's1', turns: 12, tool_calls: 40, files_touched: 3, tokens_in: 100, tokens_out: 9_000, cache_read: 900_000, cache_write: 50_000, cost_usd: 1.84 },
    activity: { phrase: 'editing session.go', tool: 'Edit', at: iso(4_000), health: 'working' },
    savings: { billed_with: 0, billed_without: 0, saved: 0, hit_rate: 0.95, cut_pct: 0 },
    context: { tokens: 124_000, window: 200_000, pct: 62, next_call_usd: 0.031 },
    ...p,
  } as SessionSummary
}

const summary = { rate_limits: { five_hour: { used_percentage: 41, resets_at: Math.round((now + 3_600_000) / 1000) } } } as unknown as Summary

function show(s: SessionSummary, sum: Summary | undefined = summary) {
  return render(<Inspector session={s} sessionId={s.session_id} hasPermission={false} onClose={() => {}} onDetach={() => {}} summary={sum} />)
}

/** The Now section, once its subagent tree is drawn. */
async function nowTree() {
  const section = await screen.findByRole('region', { name: 'Now' })
  await within(section).findByRole('list', { name: 'Subagents' })
  return section
}

/** The entries of Now's subagent tree, in order (an opened *N done* included). */
function entries(section: HTMLElement): HTMLElement[] {
  return [...section.querySelectorAll<HTMLElement>('[data-subagent]')]
}

describe('the agent cockpit', () => {
  it('reads the session’s cost, context, the call running now and the recent calls', async () => {
    setLook('context', 'full')
    show(agent())
    expect(screen.getByRole('heading', { name: 'Agent' })).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Working')
    expect(screen.getByRole('button', { name: /^Cost \$1\.84\. Choose what this line shows/ })).toBeInTheDocument()
    expect(screen.getByRole('meter', { name: 'Context used' })).toHaveAttribute('aria-valuenow', '62')
    expect(screen.getByText(/re-reads it for/)).toHaveTextContent('$0.03')
    const timeline = screen.getByRole('region', { name: 'Recent tool calls' })
    await within(timeline).findByText('Edit')
    expect(within(timeline).getByText('go test ./internal/...')).toBeInTheDocument()
    expect(within(timeline).getByText('38s')).toBeInTheDocument()
    const nowCard = screen.getByRole('region', { name: 'Now' })
    expect(within(nowCard).getByText('Editing')).toBeInTheDocument()
    expect(within(nowCard).getByText('session.go')).toBeInTheDocument()
    showNumbers()
    expect(lastCallOffered()).toHaveTextContent('$0.07')
    expect(await screen.findByText('1 file')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  // "You moved the context window size too far down — it's needed info.
  // Make it compact or like now; plan and limits too" (owner, 2026-10-14,
  // translated).
  it('puts the context and the plan right under Now, above the spend, compact by default', () => {
    show(agent())
    const order = ['Now', 'Context', 'Plan limits', 'Spend', 'Recent tool calls'].map((name) => screen.getByRole('region', { name }))
    for (let i = 1; i < order.length; i++) {
      expect(order[i - 1]!.compareDocumentPosition(order[i]!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    }
    const ctx = screen.getByRole('region', { name: 'Context' })
    expect(ctx).toHaveAttribute('data-look', 'compact')
    expect(within(ctx).getByRole('meter', { name: 'Context used' })).toHaveAttribute('aria-valuenow', '62')
    expect(ctx).toHaveTextContent('62% · 124.0k / 200.0k')
    expect(ctx).not.toHaveTextContent('re-reads')
    // Before the subscription list answers (here it never does), the day's
    // windows are this session's one row: 59% left of the 5-hour window, big,
    // open by default (owner, 2026-12-02, mockup B+C).
    const plan = screen.getByRole('region', { name: 'Plan limits' })
    const rows = within(plan).getAllByRole('listitem')
    expect(rows).toHaveLength(1)
    expect(rows[0]).toHaveAttribute('data-current', 'true')
    expect(within(plan).getByRole('button', { name: 'Plan limits' })).toHaveAttribute('aria-expanded', 'true')
    expect(rows[0]!.querySelector('[data-plan-big] [data-plan-left]')).toHaveTextContent('59%')
    expect(rows[0]).toHaveTextContent(/Claude Code.*59%of the 5-hour limit left/)
    expect(rows[0]!.querySelector('[data-plan-button]')).not.toBeNull()
    expect(within(plan).getByRole('link', { name: 'Open plan limits' })).toHaveAttribute('href', '#/cost?section=limits')
  })

  // Owner, 2026-12-02 (translated): "I must always see whether it is open or
  // folded". The fold is kept per session, like the other sections.
  it('folds Plan limits on its heading, per session, the plan button kept', () => {
    const { unmount } = show(agent())
    const plan = () => screen.getByRole('region', { name: 'Plan limits' })
    fireEvent.click(within(plan()).getByRole('button', { name: 'Plan limits' }))
    expect(plan()).toHaveAttribute('data-plan-open', 'false')
    expect(within(plan()).getByRole('button', { name: 'Plan limits' })).toHaveAttribute('aria-expanded', 'false')
    expect(plan().querySelector('[data-plan-big]')).toBeNull()
    expect(plan().querySelector('[data-plan-line]')).toHaveTextContent(/59%(5h|week) left/)
    expect(plan().querySelector('[data-plan-button]')).not.toBeNull()
    expect(ownLayout('s1')?.looks.plan).toBe('compact')
    expect(getLooks().plan).toBe('full') // the global layout is untouched
    unmount()
    show(agent({ session_id: 's2' }))
    expect(screen.getByRole('region', { name: 'Plan limits' })).toHaveAttribute('data-plan-open', 'true')
  })

  // Owner, 2026-12-01 (translated: "agreed on every point"): one thin row per
  // subscription used this week, this session's first, the rest in order.
  it('lists a row per subscription used in seven days, this session’s first and marked', async () => {
    const win = (window: 'five_hour' | 'seven_day', used: number) => ({ window, used_percentage: used, resets_at: Math.round(now / 1000) + 3600, observed_at: now })
    const sub = (agent: 'claude' | 'codex', id: string, label: string, sessions: number, windows: ReturnType<typeof win>[]) =>
      ({ id, agent, label, default: id === 'default', dir: '', signed_in: true, login_command: '', windows, sessions_7d: sessions, cost_7d_usd: 0, running: 0 })
    h.subs = {
      home: '/h',
      agents: [
        { agent: 'claude', label: 'Claude Code', installed: true, subscriptions: [sub('claude', 'default', 'Own sign-in', 38, [win('five_hour', 38), win('seven_day', 21)]), sub('claude', 'zen', 'Zen', 9, [win('five_hour', 66), win('seven_day', 29)]), sub('claude', 'old', 'Old', 0, [])] },
        { agent: 'codex', label: 'Codex', installed: true, subscriptions: [sub('codex', 'default', 'Own sign-in', 45, [win('seven_day', 45)])] },
      ],
    }
    show(agent({ subscription: 'zen' }))
    const plan = await screen.findByRole('region', { name: 'Plan limits' })
    await waitFor(() => expect(within(plan).getAllByRole('listitem')).toHaveLength(3))
    const rows = within(plan).getAllByRole('listitem')
    expect(rows.map((r) => r.getAttribute('data-plan-row'))).toEqual(['claude:zen', 'claude:default', 'codex:default'])
    expect(rows[0]).toHaveAttribute('data-current', 'true')
    expect(rows[1]).not.toHaveAttribute('data-current')
    // The tighter window's left, calm: 34% lasts until its reset at this pace.
    expect(rows[0]!.querySelector('[data-plan-left]')).toHaveTextContent('34%')
    expect(rows[0]!.querySelector('[data-plan-left]')!.className).toContain('text-fg')
    expect(rows[1]!.querySelector('[data-plan-left]')).toHaveTextContent('62%')
    expect(rows[2]).toHaveTextContent(/^Codex/)
    // The details are in the hover title: nothing grows on hover.
    expect(rows[1]!.querySelector('[title*="7 days"]')!.getAttribute('title')).toMatch(/7 days: 38 sessions/)
  })

  // Owner, 2026-12-01 (translated: "variant C, because I want to always see
  // which subscription I'm on"): the subscription after the name, its ▾ the
  // way onto another account; Plan limits' other Claude Code rows offer
  // Continue here (variant 2). Another Claude Code sign-in is a move of the
  // same conversation (continue-on), asked in one line; Codex a relay.
  describe('the subscription after the name, and Continue here', () => {
    const win = (window: 'five_hour' | 'seven_day', used: number) => ({ window, used_percentage: used, resets_at: Math.round(now / 1000) + 3600, observed_at: now })
    const sub = (agent: 'claude' | 'codex', id: string, label: string, sessions: number) =>
      ({ id, agent, label, default: id === 'default', dir: '', signed_in: true, login_command: '', windows: [win('five_hour', 38), win('seven_day', 21)], sessions_7d: sessions, cost_7d_usd: 0, running: 0 })
    const twoClaude = () => ({
      home: '/h',
      agents: [
        { agent: 'claude', label: 'Claude Code', installed: true, subscriptions: [sub('claude', 'default', 'Dspv', 38), sub('claude', 'zen', 'Zen', 9)] },
        { agent: 'codex', label: 'Codex', installed: true, subscriptions: [sub('codex', 'default', 'Own sign-in', 45)] },
      ],
    })
    afterEach(() => { localStorage.removeItem('caprock.device.token') })

    // Between turns: the agent idle, no call running.
    const idle = (p: Partial<SessionSummary> = {}) => agent({ activity: undefined, ...p })

    it('names the subscription after the title; its ▾ moves to Zen, relays to Codex, ticks the current one', async () => {
      h.subs = twoClaude()
      show(idle())
      const head = document.querySelector('[data-hero-head]') as HTMLElement
      const button = await within(head).findByRole('button', { name: /On Dspv/ })
      expect(button).toHaveTextContent(/^Dspv$/)
      expect(button.querySelector('[data-account-chevron] svg')).not.toBeNull()
      // In the title's group, after the title: the title ellipsizes, the name never.
      const group = head.querySelector('[data-hero-title]')!
      expect(group.firstElementChild?.tagName).toBe('H3')
      expect(group.firstElementChild).toHaveClass('truncate')
      expect(button).toHaveClass('shrink-0')
      // No longer on the model chip, nor a row of its own.
      expect(document.querySelector('[data-hero-model]')).not.toHaveTextContent('Dspv')
      expect(screen.queryByRole('button', { name: /Continue on another account…/ })).toBeNull()
      fireEvent.click(button)
      const menu = screen.getByRole('menu', { name: 'Move this conversation' })
      const items = within(menu).getAllByRole('menuitemradio')
      expect(items.map((i) => i.textContent)).toEqual(['Dspvnow✓', expect.stringMatching(/^Zen62% (5h|week) left$/), 'Codex'])
      expect(items.map((i) => i.getAttribute('data-go'))).toEqual(['current', 'move', 'relay'])
      expect(items[0]).toHaveAttribute('aria-checked', 'true')
      // Each entry leads with its agent's icon.
      expect(items.every((i) => i.querySelector('svg, img'))).toBe(true)
      fireEvent.keyDown(menu, { key: 'Escape' })
      expect(screen.queryByRole('menu')).toBeNull()

      // Zen: the one-line question under the name row, then continue-on with Zen.
      fireEvent.click(button)
      fireEvent.click(within(screen.getByRole('menu')).getByRole('menuitemradio', { name: /Zen/ }))
      const ask = await screen.findByRole('group', { name: 'Move this conversation to Zen' })
      expect(ask).toHaveTextContent('Move this conversation to Zen? It continues there with its full history; this session ends.')
      expect(screen.queryByRole('dialog')).toBeNull()
      expect(h.continued).toEqual([])
      fireEvent.click(within(ask).getByRole('button', { name: 'Confirm' }))
      await waitFor(() => expect(h.continued).toEqual([['s1', 'zen']]))
      await waitFor(() => expect(screen.queryByRole('group', { name: 'Move this conversation to Zen' })).toBeNull())
    })

    it('sends Codex to the relay’s dialog, never to continue-on', async () => {
      h.subs = twoClaude()
      show(idle())
      fireEvent.click(await screen.findByRole('button', { name: /On Dspv/ }))
      fireEvent.click(within(screen.getByRole('menu')).getByRole('menuitemradio', { name: 'Codex' }))
      expect(await screen.findByRole('dialog', { name: 'Continue in Codex · Own sign-in' })).toBeInTheDocument()
      expect(screen.queryByRole('group', { name: /Move this conversation to/ })).toBeNull()
      expect(h.continued).toEqual([])
    })

    it('waits for the turn: a moving session’s move reads “after this turn” and sends nothing', async () => {
      h.subs = twoClaude()
      show(agent({ subscription: 'zen' }))
      fireEvent.click(await screen.findByRole('button', { name: /On Zen/ }))
      const dspv = within(screen.getByRole('menu')).getByRole('menuitemradio', { name: /Dspv/ })
      expect(dspv).toHaveAttribute('aria-disabled', 'true')
      expect(dspv).toHaveTextContent('after this turn')
      fireEvent.click(dspv)
      expect(screen.queryByRole('group', { name: /Move this conversation to/ })).toBeNull()
      // The relay is not a move: it does not wait.
      expect(within(screen.getByRole('menu')).getByRole('menuitemradio', { name: /Codex/ })).not.toHaveAttribute('aria-disabled')
      fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
      const plan = screen.getByRole('region', { name: 'Plan limits' })
      await waitFor(() => expect(within(plan).getAllByRole('listitem')).toHaveLength(3))
      const go = within(plan).getByRole('button', { name: /^Continue on Dspv, after this turn\./ })
      expect(go).toHaveAttribute('aria-disabled', 'true')
      expect(go.title).toMatch(/Moves after this turn$/)
      fireEvent.click(go)
      expect(screen.queryByRole('group', { name: /Move this conversation to/ })).toBeNull()
      expect(h.continued).toEqual([])
    })

    // Owner, 2026-12-02 (variant B): the session's own subscription is the
    // full row; the others are one quiet line, another Claude Code sign-in a
    // move asked under the block.
    it('offers the move on the other Claude Code entry only, and asks under the block', async () => {
      h.subs = twoClaude()
      show(idle({ subscription: 'zen' }))
      const plan = await screen.findByRole('region', { name: 'Plan limits' })
      await waitFor(() => expect(within(plan).getAllByRole('listitem')).toHaveLength(3))
      const rows = within(plan).getAllByRole('listitem')
      expect(rows.map((r) => r.getAttribute('data-plan-row'))).toEqual(['claude:zen', 'claude:default', 'codex:default'])
      expect(document.querySelector('[data-plan-now]')).toBeNull()
      expect(rows.map((r) => !!r.querySelector('[data-plan-continue]'))).toEqual([false, true, false])
      expect(rows[0]!.closest('[data-plan-own]')).not.toBeNull()
      expect(rows[1]!.closest('[data-plan-others]')).not.toBeNull()
      // The percent left, as on the full row; no bars on the quiet line.
      expect(rows[1]!.querySelector('[data-plan-left]')).toHaveTextContent('62%')
      expect(rows[1]!.querySelector('[data-plan-bars]')).toBeNull()
      const go = within(rows[1]!).getByRole('button', { name: /^Continue on Dspv\./ })
      expect(go).toHaveTextContent('Dspv62%')
      // The session's own row carries its plan; a Codex one would not.
      expect(rows[0]!.querySelector('[data-plan-button]')).not.toBeNull()
      fireEvent.click(go)
      const ask = within(plan).getByRole('group', { name: 'Move this conversation to Dspv' })
      fireEvent.click(within(ask).getByRole('button', { name: 'Confirm' }))
      await waitFor(() => expect(h.continued).toEqual([['s1', 'default']]))
    })

    // ADR-090 amended 2026-12-01: a session Caprock did not start is copied
    // and resumed on the other sign-in, and left running where it is.
    it('moves a session it did not start too, saying the original stays open', async () => {
      h.subs = twoClaude()
      show(idle({ owned: false }))
      fireEvent.click(await screen.findByRole('button', { name: /On Dspv/ }))
      fireEvent.click(within(screen.getByRole('menu')).getByRole('menuitemradio', { name: /Zen/ }))
      const ask = await screen.findByRole('group', { name: 'Move this conversation to Zen' })
      expect(ask).toHaveTextContent('Move this conversation to Zen? It continues there with its full history; the original stays open where it runs.')
      expect(ask).not.toHaveTextContent('this session ends')
      fireEvent.click(within(ask).getByRole('button', { name: 'Confirm' }))
      await waitFor(() => expect(h.continued).toEqual([['s1', 'zen']]))
      await waitFor(() => expect(screen.queryByRole('group', { name: /Move this conversation to/ })).toBeNull())
    })

    // Owner, 2026-12-02: ending the process ends its subagents, shells and
    // monitors; the question says so first, in a line of its own.
    it('warns what background work the move stops, only when it ends the process', async () => {
      h.subs = twoClaude()
      // As the daemon reports it: the turn ended, "working" on its background work.
      const bg = {
        activity: { phrase: 'waiting on background work · 2 agents, 1 monitor', at: iso(4_000), health: 'working' as const, background: 2, background_tasks: 1 },
        background_work: [{ kind: 'monitor', id: 'm', command: 'tail -F x', started_at: 1 }],
      } as Partial<SessionSummary>
      const { unmount } = show(idle(bg))
      fireEvent.click(await screen.findByRole('button', { name: /On Dspv/ }))
      fireEvent.click(within(screen.getByRole('menu')).getByRole('menuitemradio', { name: /Zen/ }))
      const ask = await screen.findByRole('group', { name: 'Move this conversation to Zen' })
      const warn = ask.querySelector('[data-move-stops]')
      expect(warn).toHaveTextContent('Its background work stops: 2 subagents, 1 monitor.')
      expect(warn).toHaveClass('text-warn')
      // Its own line, between the question and the buttons.
      expect(warn?.tagName).toBe('P')
      expect(warn?.nextElementSibling?.querySelector('[data-move-go]')).not.toBeNull()
      // Confirm stays possible: the owner decides.
      expect(within(ask).getByRole('button', { name: 'Confirm' })).toBeEnabled()
      unmount()

      // Left running where it runs: its work keeps running there, nothing extra.
      show(idle({ ...bg, owned: false }))
      fireEvent.click(await screen.findByRole('button', { name: /On Dspv/ }))
      fireEvent.click(within(screen.getByRole('menu')).getByRole('menuitemradio', { name: /Zen/ }))
      const left = await screen.findByRole('group', { name: 'Move this conversation to Zen' })
      expect(left.querySelector('[data-move-stops]')).toBeNull()
      expect(left).not.toHaveTextContent('background work')
    })

    it('says nothing extra when the session has no background work', async () => {
      h.subs = twoClaude()
      show(idle())
      fireEvent.click(await screen.findByRole('button', { name: /On Dspv/ }))
      fireEvent.click(within(screen.getByRole('menu')).getByRole('menuitemradio', { name: /Zen/ }))
      const ask = await screen.findByRole('group', { name: 'Move this conversation to Zen' })
      expect(ask.querySelector('[data-move-stops]')).toBeNull()
    })

    it('shows the daemon’s reason when it refuses the move', async () => {
      h.subs = twoClaude()
      h.continueErr = new Error('the folder this session began in no longer exists')
      show(idle())
      fireEvent.click(await screen.findByRole('button', { name: /On Dspv/ }))
      fireEvent.click(within(screen.getByRole('menu')).getByRole('menuitemradio', { name: /Zen/ }))
      const ask = await screen.findByRole('group', { name: 'Move this conversation to Zen' })
      fireEvent.click(within(ask).getByRole('button', { name: 'Confirm' }))
      expect(await within(ask).findByRole('alert')).toHaveTextContent('the folder this session began in no longer exists')
      fireEvent.click(within(ask).getByRole('button', { name: 'Cancel' }))
      expect(screen.queryByRole('group', { name: /Move this conversation to/ })).toBeNull()
    })

    it('offers nothing on a Codex session’s Claude rows', async () => {
      h.subs = twoClaude()
      show(agent({ agent: 'codex', model: 'gpt-5', model_display: 'GPT-5' }))
      const plan = await screen.findByRole('region', { name: 'Plan limits' })
      await waitFor(() => expect(within(plan).getAllByRole('listitem').length).toBeGreaterThan(1))
      expect(plan.querySelector('[data-plan-continue]')).toBeNull()
      // The Codex row has its own plan button, offering ChatGPT's plans — never
      // the Claude main plan (it had none before 2026-12-16, the gap fixed).
      expect(plan.querySelector('[data-plan-own] [data-plan-row]')).toHaveAttribute('data-plan-row', 'codex:default')
      const button = plan.querySelector<HTMLElement>('[data-plan-button]')
      expect(button).toHaveTextContent('plan?')
      fireEvent.click(button!)
      const menu = await screen.findByRole('menu', { name: 'Plan' })
      expect(within(menu).getByRole('menuitemradio', { name: /ChatGPT Plus/ })).toBeInTheDocument()
      expect(within(menu).queryByRole('menuitemradio', { name: /Ultra/ })).toBeNull()
      expect(within(menu).getByRole('menuitemradio', { name: /No plan/ })).toHaveAttribute('aria-checked', 'true')
    })

    it('on a paired device, the name without ▾ and no Continue here', async () => {
      localStorage.setItem('caprock.device.token', 'tok')
      h.subs = twoClaude()
      show(agent())
      const head = document.querySelector('[data-hero-head]') as HTMLElement
      await waitFor(() => expect(head.querySelector('[data-hero-account]')).toHaveTextContent('· Dspv'))
      expect(head.querySelector('[data-hero-account]')?.tagName).toBe('SPAN')
      expect(head.querySelector('[data-hero-account]')).not.toHaveTextContent('▾')
      const plan = await screen.findByRole('region', { name: 'Plan limits' })
      await waitFor(() => expect(within(plan).getAllByRole('listitem')).toHaveLength(3))
      expect(plan.querySelector('[data-plan-continue]')).toBeNull()
    })

    it('says nothing after the name when the agent has one sign-in', async () => {
      h.subs = { home: '/h', agents: [{ agent: 'claude', label: 'Claude Code', installed: true, subscriptions: [sub('claude', 'default', 'Dspv', 38)] }] }
      show(agent())
      await screen.findByRole('region', { name: 'Plan limits' })
      await waitFor(() => expect(within(screen.getByRole('region', { name: 'Plan limits' })).getAllByRole('listitem')).toHaveLength(1))
      expect(document.querySelector('[data-hero-account]')).toBeNull()
    })
  })

  it('switches each section between compact and full on its label, and remembers it', () => {
    const { unmount } = show(agent())
    const ctx = () => screen.getByRole('region', { name: 'Context' })
    const ctxLabel = within(ctx()).getByRole('button', { name: 'Context' })
    expect(ctxLabel).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(ctxLabel)
    expect(ctx()).toHaveAttribute('data-look', 'full')
    expect(ctx()).toHaveTextContent('re-reads it for $0.03')
    // A fresh page reads the choice back.
    unmount()
    resetLooksForTest()
    show(agent())
    expect(ctx()).toHaveAttribute('data-look', 'full')
    fireEvent.click(within(ctx()).getByRole('button', { name: 'Context' }))
    expect(ctx()).toHaveAttribute('data-look', 'compact')
  })

  it('falls back to compact when the stored looks are broken', () => {
    localStorage.setItem(LOOKS_KEY, '{not json')
    resetLooksForTest()
    expect(getLooks()).toEqual({ context: 'compact', limits: 'compact', plan: 'full', tools: 'full', now: 'full', tasks: 'full', changes: 'full', ci: 'full', release: 'full', processes: 'full' })
    localStorage.setItem(LOOKS_KEY, JSON.stringify({ context: 'huge', limits: 'full', tools: 7 }))
    resetLooksForTest()
    expect(getLooks()).toMatchObject({ context: 'compact', limits: 'full', tools: 'full' })
    show(agent())
    expect(screen.getByRole('region', { name: 'Context' })).toHaveAttribute('data-look', 'compact')
  })

  it('warns of a loop only when there is one', () => {
    show(agent({ loop: { kind: 'loop', session_id: 's1', tool: 'Bash', count: 7, window_min: 3, sample: 'npm test', first_ts: iso(90_000), last_ts: iso(5_000), ts: iso(5_000), tax_usd: 0.42 } }))
    const alert = screen.getByRole('alert')
    expect(alert).toHaveTextContent('This session ran the same command 7 times in 2 minutes')
    expect(alert).toHaveTextContent('$0.42 re-reading context')
  })

  it('shows only what an agent reports: no context bar, no plan for OpenCode', () => {
    show(agent({ agent: 'opencode', context: undefined, context_note: 'no turn yet' }))
    expect(screen.queryByRole('meter', { name: 'Context used' })).toBeNull()
    expect(screen.getByText('no turn yet')).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Plan limits' })).toBeNull()
  })

  // The owner's 36-hour session: subagents in parallel logged 635 tool calls
  // in an hour, so its newest 400 events held none of the parent's own, and
  // the panel said "No tool calls yet" over thousands of them.
  it('shows a busy parent’s own calls, fetched as the main thread’s', async () => {
    show(agent({ live_subagents: 2 }))
    const timeline = screen.getByRole('region', { name: 'Recent tool calls' })
    expect(await within(timeline).findByText('go test ./internal/...')).toBeInTheDocument()
    expect(h.mainAsked.at(-1)).toEqual(['tool.pre', 'tool.post', 'turn.assistant'])
    showNumbers()
    expect(lastCallOffered()).toHaveTextContent('$0.07')
  })

  it('lists the subagents at work: type, task, current call, calls made, and who waits on you', async () => {
    setSubagentFields({ calls: true, cost: true, model: true, time: true })
    h.subagents = {
      working: [
        { agent_id: 'a827d9', agent_type: 'general-purpose', description: 'Fix the cockpit', tool_calls: 42, started_at: now - 600_000, last_at: now - 1_000, tool: 'Bash', detail: 'go test ./...', tool_at: now - 12_000, running: true, asking: false },
        { agent_id: 'b11', agent_type: 'Explore', tool_calls: 7, started_at: now - 60_000, last_at: now - 2_000, tool: 'Edit', detail: 'session.go', tool_at: now - 5_000, running: false, asking: false },
        { agent_id: 'c22', agent_type: 'general-purpose', tool_calls: 1, started_at: now - 9_000, last_at: now - 3_000, tool: 'Bash', detail: 'rm -f out/*', tool_at: now - 4_000, running: true, asking: true },
      ],
      finished: 3,
    }
    try {
      show(agent({ live_subagents: 3 }))
      const section = await nowTree()
      expect(section.querySelector('[data-agents-head]')).toHaveTextContent('Subagents · 3')
      expect(section).toHaveTextContent('3 done')
      const rows = entries(section)
      // The type is a letter, its name on hover; the words are what it is doing.
      expect(within(rows[0]!).getByLabelText('general-purpose')).toHaveTextContent('G')
      expect(within(rows[1]!).getByLabelText('Explore')).toHaveTextContent('E')
      expect(rows[0]!.querySelector('[data-doing]')).toHaveTextContent('Fix the cockpit')
      // The figures are under the phrase, never beside it.
      const meta = rows[0]!.querySelector('[data-subagent-meta]')!
      expect(meta).toHaveTextContent('Bashgo test ./...')
      expect(meta).toHaveTextContent(/go test \.\/\.\.\.\d+s/)
      expect(meta.querySelector('[data-figures]')).toHaveTextContent(/^42 calls · 10m 0\ds$/)
      // No task and no daemon phrase: the call itself leads, once.
      expect(rows[1]!.querySelector('[data-doing]')).toHaveTextContent('Edit session.go')
      expect(rows[1]).toHaveTextContent('7 calls')
      expect(rows[1]).not.toHaveTextContent('waiting on you')
      expect(rows[2]).toHaveTextContent('waiting on you')
      expect(rows[2]).toHaveTextContent('1 call')
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  // Owner, 2026-12-15: a Codex session's panel never showed its subagents —
  // the read was Claude Code's alone (#466), from before Codex's spawn_agent
  // threads were stored under their parent.
  it('lists a Codex session’s own subagents, working and finished', async () => {
    h.subagents = {
      working: [{ agent_id: '01a0bff5-w', agent_type: 'Noether', description: 'fix_tests', tool_calls: 1, started_at: now - 60_000, last_at: now - 1_000, tool: 'exec', detail: 'rg TODO', tool_at: now - 2_000, running: true, asking: false, model_display: 'GPT-5-Codex' }],
      finished: 1,
      recent: [{ agent_id: '01a0bff5-d', agent_type: 'Euclid', description: 'audit', tool_calls: 1, started_at: now - 300_000, stopped_at: now - 240_000 }],
    }
    try {
      show(agent({ agent: 'codex', model: 'gpt-5-codex', model_display: 'GPT-5-Codex', live_subagents: 1 }))
      const section = await nowTree()
      expect(section.querySelector('[data-agents-head]')).toHaveTextContent('Subagents · 1')
      fireEvent.click(within(section).getByRole('button', { name: /1 done/ }))
      const [w, d] = entries(section)
      expect(within(w!).getByLabelText('Noether')).toHaveTextContent('N')
      expect(w!.querySelector('[data-doing]')).toHaveTextContent('fix_tests')
      expect(d).toHaveAttribute('data-done', 'true')
      expect(d).toHaveTextContent('audit')
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  // Claude Code's own list says "general-purpose  Rerunning AppShell and
  // DiffFiles tests"; the row leads with that kind of phrase, not the raw
  // command (owner, 2026-10-13, translated). "The text doesn't show enough"
  // (owner, 2026-10-14, translated): the whole row, two lines.
  it('leads a subagent row with what it is doing now, across the row, up to two lines', async () => {
    h.subagents = {
      working: [
        { agent_id: 'a1', agent_type: 'general-purpose', description: 'Fix the cockpit', tool_calls: 9, started_at: now - 60_000, last_at: now - 1_000, tool: 'Bash', detail: 'go -C /Users/x test ./...', tool_at: now - 2_000, running: true, asking: false, doing: 'Rerun the store tests', doing_from: 'call' },
        { agent_id: 'b2', agent_type: 'Plan', tool_calls: 0, started_at: now - 2_000, last_at: now - 1_000, running: false, asking: false },
      ],
      finished: 0,
    }
    try {
      show(agent({ live_subagents: 2 }))
      const section = await nowTree()
      const [a, b] = entries(section)
      const doing = a!.querySelector('[data-doing]')
      expect(doing).toHaveTextContent('Rerun the store tests')
      expect(doing).toHaveAttribute('data-doing', 'call')
      // Two lines, not one truncated; the whole phrase on hover.
      expect(doing).toHaveClass('line-clamp-2')
      expect(doing).not.toHaveClass('truncate')
      expect(a!.querySelector('button[aria-expanded]')).toHaveAttribute('title', expect.stringContaining('Rerun the store tests'))
      // The phrase is the command's own description: the raw command is not repeated.
      expect(a).not.toHaveTextContent('go -C')
      // Cost and time by default: no cost known yet, so the time alone.
      expect(a!.querySelector('[data-figures]')).toHaveTextContent(/^1m 0\ds$/)
      expect(a).not.toHaveTextContent('calls')
      expect(within(b!).getByLabelText('Plan')).toHaveTextContent('P')
      expect(b).toHaveTextContent('starting')
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  // "In subagents I don't see which model is used and costs" (owner,
  // 2026-10-09, translated). A cost the daemon does not know is not drawn.
  it('shows each subagent’s model, time and cost, the finished ones dimmed in their place, and the total', async () => {
    setSubagentFields({ calls: true, cost: true, model: true, time: true })
    h.subagents = {
      working: [
        { agent_id: 'a1', agent_type: 'general-purpose', tool_calls: 4, started_at: now - 125_000, last_at: now - 1_000, tool: 'Bash', detail: 'go test ./...', tool_at: now - 3_000, running: true, asking: false, model: 'claude-haiku-4-5', model_display: 'Haiku 4.5', cost_usd: 0.42 },
        { agent_id: 'b2', agent_type: 'Explore', tool_calls: 1, started_at: now - 9_000, last_at: now - 2_000, tool: 'Read', detail: 'a.go', tool_at: now - 4_000, running: false, asking: false, model_display: 'Sonnet 4.5' },
      ],
      finished: 2,
      recent: [{ agent_id: 'c3', agent_type: 'Explore', description: 'Map the store', tool_calls: 6, started_at: now - 300_000, stopped_at: now - 180_000, model_display: 'Sonnet 4.5', cost_usd: 1.1 }],
      cost_usd: 1.52,
    }
    try {
      show(agent({ live_subagents: 2 }))
      const section = await nowTree()
      const head = section.querySelector('[data-agents-head]')!
      expect(head).toHaveTextContent('Subagents · 2')
      // While any works, what the working ones cost beside how long the
      // oldest has run (owner, 2026-12-12: the session's sum beside 22m read
      // as the running one's cost). b2's cost is unknown: no partial sum.
      expect(head.querySelector('[data-agents-figures]')).toHaveTextContent(/^2m 0\ds$/)
      expect(head).toHaveAttribute('title', expect.stringContaining('over its whole life: $1.52'))
      // The finished fold into one entry; two finished, one listed: no sum.
      const done = within(section).getByRole('button', { name: /2 done/ })
      expect(done).not.toHaveTextContent('$')
      fireEvent.click(done)
      const [a, b, c] = entries(section)
      expect(c).toHaveAttribute('data-done', 'true')
      expect(c).toHaveTextContent('Map the store')
      expect(within(c!).getByLabelText('finished')).toHaveTextContent('✓')
      expect(c!.querySelector('[data-figures]')).toHaveTextContent('6 calls · $1.10 · Sonnet 4.5 · 2m 00s')
      expect(a!.querySelector('[data-figures]')).toHaveTextContent(/^4 calls · \$0\.42 · Haiku 4\.5 · 2m 0\ds$/)
      expect(b).toHaveTextContent('Sonnet 4.5')
      expect(b).not.toHaveTextContent('$')
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  // Owner, 2026-11-23: one subagent stayed "working" after the lead's
  // process restarted; the daemon now lists it stopped, saying why.
  it('marks a subagent stopped by a restart grey, saying why, not a green finish', async () => {
    h.subagents = {
      working: [{ agent_id: 'w1', agent_type: 'Explore', tool_calls: 1, started_at: now - 9_000, last_at: now - 2_000, tool: 'Read', detail: 'a.go', tool_at: now - 4_000, running: false, asking: false }],
      finished: 1,
      recent: [{ agent_id: 'r1', agent_type: 'general-purpose', description: 'Fix the tiles', tool_calls: 3, started_at: now - 900_000, stopped_at: now - 600_000, ended_by: 'restart' }],
    }
    try {
      show(agent({ live_subagents: 1 }))
      const section = await nowTree()
      const done = within(section).queryByRole('button', { name: /1 done/ })
      if (done) fireEvent.click(done)
      const row = await waitFor(() => {
        const r = section.querySelector('[data-subagent="r1"]')
        if (!r) throw new Error('no row')
        return r
      })
      const mark = row.querySelector('[data-ended-by="restart"]')!
      expect(mark).toHaveTextContent('stopped')
      expect(mark).toHaveAttribute('title', 'stopped when the session restarted')
      expect(within(row as HTMLElement).queryByLabelText('finished')).toBeNull()
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  // "Maybe a switch for what to see?" (owner, 2026-10-14, translated).
  it('lets the viewer pick what each subagent row shows, and remembers it', async () => {
    h.subagents = {
      working: [{ agent_id: 'a1', agent_type: 'Explore', description: 'Map the store', tool_calls: 4, started_at: now - 125_000, last_at: now - 1_000, tool: 'Read', detail: 'a.go', tool_at: now - 3_000, running: true, asking: false, model_display: 'Haiku 4.5', cost_usd: 0.42 }],
      finished: 0,
    }
    try {
      show(agent({ live_subagents: 1 }))
      const section = await nowTree()
      const row = () => entries(section)[0]!
      expect(row().querySelector('[data-figures]')).toHaveTextContent(/^\$0\.42 · 2m 0\ds$/)
      const show_ = within(section).getByRole('button', { name: /^Show: Cost\./ })
      fireEvent.click(show_)
      fireEvent.click(screen.getByRole('menuitemradio', { name: 'Full' }))
      expect(row().querySelector('[data-figures]')).toHaveTextContent(/^4 calls · \$0\.42 · Haiku 4\.5 · 2m 0\ds$/)
      expect(JSON.parse(localStorage.getItem('caprock.app.subagent-fields')!)).toEqual({ calls: true, cost: true, model: true, time: true })
      // One figure off: a custom mix, the menu stays open.
      fireEvent.click(within(section).getByRole('button', { name: /^Show: Full\./ }))
      fireEvent.click(screen.getByRole('menuitemcheckbox', { name: 'Model' }))
      expect(screen.getByRole('menuitemcheckbox', { name: 'Model' })).toHaveAttribute('aria-checked', 'false')
      expect(row().querySelector('[data-figures]')).toHaveTextContent(/^4 calls · \$0\.42 · 2m 0\ds$/)
      expect(within(section).getByRole('button', { name: /^Show: Custom\./ })).toBeInTheDocument()
      // Compact: the letter and the phrase alone.
      fireEvent.click(screen.getByRole('menuitemradio', { name: 'Compact' }))
      expect(row().querySelector('[data-subagent-meta]')).toBeNull()
      expect(row()).toHaveTextContent('Map the store')
      // A fresh read from storage keeps the choice.
      resetSubagentFieldsForTest()
      expect(getSubagentFields()).toEqual({ calls: false, cost: false, model: false, time: false })
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  it('has no subagent section while none works', async () => {
    show(agent())
    await screen.findByRole('region', { name: 'Recent tool calls' })
    expect(screen.queryByRole('list', { name: 'Subagents' })).toBeNull()
    expect(screen.queryByRole('group', { name: 'How Now draws its subagents' })).toBeNull()
  })

  // A subagent's dialog is drawn in the parent's terminal; the Now line says
  // whose it is and what the command does, not a cut-off `C=/pri…`.
  it('names a subagent that waits for approval', async () => {
    h.permission = { id: 'p1', tool: 'Bash', detail: 'C=/private/tmp/caps3; rm -f $C/*; ls $C', since: iso(2_000), agent_id: 'a827d9', agent_type: 'general-purpose' }
    try {
      show(agent())
      const nowCard = screen.getByRole('region', { name: 'Now' })
      expect(await within(nowCard).findByText('Subagent (general-purpose) wants to run Bash')).toBeInTheDocument()
      expect(within(nowCard).getByText('rm -f $C/*')).toHaveAttribute('title', 'C=/private/tmp/caps3; rm -f $C/*; ls $C')
      expect(screen.getByRole('status')).toHaveTextContent('Waiting on you')
    } finally {
      h.permission = null
    }
  })

  // The owner's session ended its turn with a background subagent still at
  // work, and the cockpit read "Waiting on you" beside "1 subagent working".
  // The daemon now narrates it as working with `background`; the cockpit says
  // so, and the Now card does not name the parent's last call as running.
  it('says background agents are working, not waiting on you, after the turn ended', async () => {
    // The count beside the chips (the matrix draws faces only).
    localStorage.setItem(SUBAGENT_LOOK_KEY, 'chips')
    show(agent({ live_subagents: 1, activity: { phrase: 'waiting on background work · 1 agent', at: iso(1_000), health: 'working', background: 1 } }))
    await screen.findByRole('region', { name: 'Recent tool calls' })
    // The state line is one word on one line (owner, 2026-10-22: "Background /
    // agents" wrapped under the portrait); the full phrase is the tooltip and
    // the accessible name; the count sits under it.
    expect(screen.getByRole('status')).toHaveTextContent(/^Background$/)
    expect(screen.getByRole('status')).toHaveClass('whitespace-nowrap')
    expect(screen.getByRole('status')).toHaveAttribute('title', 'Waiting on background work · 1 agent')
    expect(screen.getByRole('status')).toHaveAccessibleName('Waiting on background work · 1 agent')
    expect(screen.getByRole('status')).not.toHaveTextContent('Waiting')
    expect(document.querySelector('[data-hero-count]')).toHaveTextContent(/^1 working$/)
    const nowCard = screen.getByRole('region', { name: 'Now' })
    expect(within(nowCard).getByText('Waiting on background work · 1 agent')).toBeInTheDocument()
    expect(within(nowCard).queryByText(/Waiting (on|for) you|Thinking/)).toBeNull()
  })

  // The state and the mode on the name row (owner, 2026-10-29: the panel's
  // top wasted half its height); the chips in fives, compact past two full
  // lines, under the figures.
  it('puts the state on the name row and draws many subagents compact, in fives', async () => {
    h.subagents = { working: Array.from({ length: 23 }, (_, i) => ({ agent_id: `a${i}`, agent_type: 'general-purpose', tool_calls: 1, started_at: i, last_at: i, running: true, asking: false })), finished: 0 } as SubagentsNow
    localStorage.setItem(SUBAGENT_LOOK_KEY, 'chips')
    try {
      show(agent({ live_subagents: 23, started_at: now - 3_600_000 }))
      const head = document.querySelector('[data-hero-head]') as HTMLElement
      expect(within(head).getByRole('status')).toHaveTextContent('Working')
      expect(head.querySelector('[data-hero-mode]')).toBeInTheDocument()
      expect(document.querySelector('[data-hero-started]')).toHaveTextContent('Up 1h')
      const strip = await screen.findByRole('group', { name: 'Subagents' })
      expect(strip).toHaveAttribute('data-compact', 'true')
      expect(Array.from(strip.querySelectorAll('[data-chip-group]')).map((g) => g.querySelectorAll('button').length)).toEqual([5, 5, 5, 5, 3])
      expect(strip.querySelector('button')).toHaveTextContent('')
      expect(document.querySelector('[data-hero-count]')).toHaveTextContent('23 working')
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  // Owner, 2026-10-29, translated: "'Claude Code' can be replaced entirely
  // with a native icon" — and the configuration as small chips, nothing cut.
  it('marks the agent with its own icon and shows its configuration as chips: model, context, start', async () => {
    h.subagents = { working: [
      { agent_id: 'e1', agent_type: 'Explore', tool_calls: 1, started_at: 2, last_at: 2, running: true, asking: false },
      { agent_id: 'g1', agent_type: 'general-purpose', tool_calls: 1, started_at: 1, last_at: 1, running: true, asking: false },
      { agent_id: 'e2', agent_type: 'Explore', tool_calls: 1, started_at: 3, last_at: 3, running: true, asking: false },
    ], finished: 0 } as SubagentsNow
    try {
      show(agent({ live_subagents: 3, started_at: now - 6 * 86_400_000 }))
      // One mark, the badge on the matrix's portrait, never a second one on the name row.
      expect(document.querySelectorAll('[data-hero-agent]')).toHaveLength(1)
      expect(document.querySelector('[data-hero-agent]')).toHaveAccessibleName('Claude Code')
      expect(document.querySelector('[data-hero-agent] svg')).toBeInTheDocument()
      expect(document.querySelector('.cockpit-portrait [data-hero-agent]')).toBeInTheDocument()
      expect(document.querySelector('[data-hero-head] [data-hero-agent]')).toBeNull()
      expect(document.querySelector('[data-hero-pics] [data-hero-agent]')).toBeInTheDocument()
      // Not in words on the hero (the Plan limits row names its subscription).
      expect(within(document.querySelector<HTMLElement>('.cockpit-hero')!).queryByText('Claude Code')).toBeNull()
      expect(document.querySelector('[data-hero-model]')).toHaveTextContent('Opus 5.5')
      expect(document.querySelector('[data-hero-context] .text-warn')).toHaveTextContent('62%')
      expect(document.querySelector('[data-hero-started]')).toHaveTextContent('Up 6d')
      const grid = await screen.findByRole('group', { name: 'Subagents' })
      expect(grid.querySelectorAll('[data-matrix-face]')).toHaveLength(3)
      // No types, no "N subagents" words in the picture.
      expect(document.querySelector('[data-hero-kinds]')).toBeNull()
      expect(document.querySelector('[data-hero-row]')).not.toHaveTextContent(/subagents|Explore/)
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
    cleanup()
    // Nothing the daemon does not report is drawn: no model, no context.
    show(agent({ model: '', model_display: undefined, context: undefined }))
    expect(document.querySelector('[data-hero-model]')).toBeNull()
    expect(document.querySelector('[data-hero-context]')).toBeNull()
    expect(document.querySelector('[data-hero-effort]')).toBeNull()
    expect(document.querySelector('[data-hero-agent]')).toHaveAccessibleName('Claude Code')
  })

  // The reasoning effort a hook named rides on the model chip; unknown, the
  // chip is the model alone.
  it('shows the reasoning effort beside the model only when the daemon reports one', () => {
    show(agent({ effort: 'high' }))
    expect(document.querySelector('[data-hero-model]')).toHaveTextContent('Opus 5.5 · high')
    expect(document.querySelector('[data-hero-effort]')).toHaveAccessibleName('high reasoning effort')
    expect(document.querySelector('[data-hero-config]')?.getAttribute('title')).toContain('high reasoning effort')
    cleanup()
    show(agent())
    expect(document.querySelector('[data-hero-model]')).toHaveTextContent('Opus 5.5')
    expect(document.querySelector('[data-hero-model]')?.textContent).not.toContain('·')
    expect(document.querySelector('[data-hero-effort]')).toBeNull()
    cleanup()
    // No model named, the effort still stands as its own chip.
    show(agent({ model: '', model_display: undefined, effort: 'xhigh' }))
    expect(document.querySelector('[data-hero-model]')).toBeNull()
    expect(document.querySelector('[data-hero-effort]')).toHaveTextContent('xhigh effort')
  })

  // The face picker the portrait opened stays one click away, on the mark.
  it('picks the session’s face from the agent’s mark', () => {
    show(agent())
    const mark = screen.getByRole('button', { name: "Change this session's face" })
    expect(mark).toHaveAttribute('title', "Claude Code · change this session's face")
    fireEvent.click(mark)
    expect(screen.getAllByRole('menuitemradio').length).toBeGreaterThan(0)
  })

  // Owner, 2026-11-06 (translated): the old three looks were "fun, but take
  // far too much space". One working, three finished, a peak of four at
  // once in the hour.
  const crowd = (counts: number[]) => ({
    working: [{ agent_id: 'g1', agent_type: 'general-purpose', description: 'Find the pricing table', tool_calls: 1, started_at: 4, last_at: 4, running: true, asking: false }],
    finished: 3,
    recent: [
      { agent_id: 'd1', agent_type: 'general-purpose', tool_calls: 2, started_at: 1, stopped_at: 5 },
      { agent_id: 'd2', agent_type: 'Explore', tool_calls: 2, started_at: 2, stopped_at: 5 },
      { agent_id: 'd3', agent_type: 'general-purpose', tool_calls: 2, started_at: 3, stopped_at: 5 },
    ],
    hour: { start: now - 59 * 60_000, step_ms: 60_000, counts, peak: Math.max(...counts) },
  }) as SubagentsNow
  const hourOf = () => Array.from({ length: 60 }, (_, i) => (i > 50 ? 1 : i > 30 ? 4 : 0))

  it('draws the subagents as face chips, the summary opening the hour, a chip opening its subagent', async () => {
    localStorage.setItem(SUBAGENT_LOOK_KEY, 'chips')
    h.subagents = crowd(hourOf())
    try {
      show(agent({ live_subagents: 1 }))
      const chips = await screen.findByRole('group', { name: 'Subagents' })
      const line = chips.closest('[data-hero-chipline]') as HTMLElement
      expect(line).toHaveAttribute('data-look', 'chips')
      // No frame beside the figures.
      expect(document.querySelector('[data-hero-subs]')).toBeNull()
      const buttons = within(chips).getAllByRole('button')
      expect(buttons).toHaveLength(4)
      expect(buttons.every((b) => b.querySelector('svg[data-face]'))).toBe(true)
      expect(buttons.map((b) => b.getAttribute('data-state'))).toEqual(['done', 'done', 'done', 'working'])
      expect(buttons[3]).toHaveAttribute('title', 'general-purpose · Find the pricing table · working')
      // The summary: how many work and the peak; a click opens the hour, a second folds it.
      const sum = within(line).getByRole('button', { name: '1 working · peak 4' })
      expect(sum.getAttribute('title')).toContain(`peak 4 at ${clockTime(now - 9 * 60_000)}`)
      expect(screen.queryByRole('img', { name: /at most 4 at once/ })).toBeNull()
      fireEvent.click(sum)
      expect(sum).toHaveAttribute('aria-expanded', 'true')
      expect(screen.getByRole('img', { name: 'Subagents at work each minute of the last hour, at most 4 at once' })).toBeInTheDocument()
      fireEvent.click(sum)
      expect(screen.queryByRole('img', { name: /at most 4 at once/ })).toBeNull()
      // A chip opens its subagent in Now's tree.
      fireEvent.click(buttons[3]!)
      expect(await screen.findByRole('list', { name: 'Latest steps' })).toBeInTheDocument()
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  it('draws nothing for the subagents in the chips or the strip when the session never had one', async () => {
    h.subagents = { working: [], finished: 0, hour: { start: now - 59 * 60_000, step_ms: 60_000, counts: Array(60).fill(0), peak: 0 } } as SubagentsNow
    try {
      for (const look of ['chips', 'strip']) {
        localStorage.setItem(SUBAGENT_LOOK_KEY, look)
        resetSubagentLookForTest()
        const { unmount } = show(agent())
        await screen.findByRole('region', { name: 'Recent tool calls' })
        expect(document.querySelector('[data-hero-chips]')).toBeEmptyDOMElement()
        expect(document.querySelector('[data-hero-subs]')).toBeNull()
        expect(document.querySelector('[data-hero-count]')).toBeNull()
        expect(screen.queryByRole('group', { name: 'How the subagents are drawn' })).toBeNull()
        unmount()
      }
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  it('draws the strip on one line: the working big, the finished grey, a sparkline that opens the hour', async () => {
    localStorage.setItem(SUBAGENT_LOOK_KEY, 'strip')
    h.subagents = crowd(hourOf())
    try {
      show(agent({ live_subagents: 1 }))
      const strip = await waitFor(() => {
        const s = document.querySelector('[data-hero-strip]')
        if (!s?.querySelector('[data-strip-face]')) throw new Error('not yet')
        return s as HTMLElement
      })
      expect(strip.querySelectorAll('[data-strip-face]')).toHaveLength(1)
      expect(strip.querySelectorAll('[data-strip-done]')).toHaveLength(3)
      expect(strip.querySelector('[data-strip-finished]')).toBeNull()
      expect(strip.querySelector('[data-hero-count]')).toHaveTextContent('1 working · peak 4')
      const spark = strip.querySelector('[data-hero-spark]') as HTMLElement
      expect(spark).toHaveAttribute('title', `peak 4 at ${clockTime(now - 9 * 60_000)}`)
      expect(spark.querySelector('polyline')).toBeInTheDocument()
      fireEvent.click(spark)
      expect(spark).toHaveAttribute('aria-expanded', 'true')
      expect(within(strip).getByRole('img', { name: 'Subagents at work each minute of the last hour, at most 4 at once' })).toBeInTheDocument()
      fireEvent.click(spark)
      expect(within(strip).queryByRole('img')).toBeNull()
      // No chip row beside it: the strip's faces are the subagents.
      expect(document.querySelector('[data-hero-chips] .cockpit-subchip')).toBeNull()
      // A face opens its subagent.
      fireEvent.click(strip.querySelector('[data-strip-face]') as HTMLElement)
      expect(await screen.findByRole('list', { name: 'Latest steps' })).toBeInTheDocument()
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  // Owner, 2026-11-06 (translated): "on the right I just want a matrix of
  // agent thumbnails and the main agent's icon, that's all — and swap:
  // pictures on the left, figures on the right." The default look.
  it('draws the matrix by default: the agent’s large tile and the faces at the left, the figures at the right', async () => {
    h.subagents = crowd(hourOf())
    try {
      show(agent({ live_subagents: 1 }))
      const grid = await screen.findByRole('group', { name: 'Subagents' })
      const row = grid.closest('[data-hero-row]') as HTMLElement
      expect(row).toHaveAttribute('data-look', 'matrix')
      // Pictures first, figures after them, right-aligned.
      const pics = row.querySelector('[data-hero-pics]')!
      const fig = row.querySelector('[data-hero-fig]')!
      expect(pics.compareDocumentPosition(fig) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(fig).toHaveAttribute('data-align', 'end')
      // The large tile is the session's portrait (owner, 2026-11-06,
      // translated: "bring the big icon back as it was, where you can set
      // the little agent's portrait"), the mark a badge on its corner; it
      // still picks the face, and wears the one picked.
      const tile = within(pics as HTMLElement).getByRole('button', { name: "Change this session's face" })
      expect(tile.parentElement).toHaveClass('cockpit-portrait')
      expect(tile.querySelector('[data-hero-portrait] svg[data-face]')).toBeInTheDocument()
      expect(tile.querySelector('[data-hero-agent]')).toHaveAccessibleName('Claude Code')
      fireEvent.click(tile)
      fireEvent.click(screen.getByRole('menuitemradio', { name: 'Crown' }))
      expect(tile.querySelector('[data-hero-portrait] svg')).toHaveAttribute('data-face', 'crown')
      // Three finished in grey, one working in colour, by start.
      const faces = Array.from(grid.querySelectorAll<HTMLElement>('[data-matrix-face]'))
      expect(faces.map((f) => f.getAttribute('data-state'))).toEqual(['done', 'done', 'done', 'working'])
      expect(faces.slice(0, 3).every((f) => f.querySelector('.cockpit-subface-done svg[data-face]'))).toBe(true)
      expect(faces[3]!.querySelector('.cockpit-subface-breathe svg[data-face]')).toBeInTheDocument()
      expect(faces[3]).toHaveAttribute('title', 'general-purpose · Find the pricing table · working')
      expect(grid).toHaveAttribute('title', `1 working · 3 finished lately · peak 4 at ${clockTime(now - 9 * 60_000)}`)
      // Nothing else in the picture: no chips row, no frame.
      expect(document.querySelector('[data-hero-chips]')).toBeEmptyDOMElement()
      expect(document.querySelector('[data-hero-subs]')).toBeNull()
      // The summary floated under the grid (shown on hover, taking no room)
      // opens the hour under the row, and stands over the chart while open.
      const sum = within(row).getByRole('button', { name: '1 working · peak 4' })
      expect(sum.closest('[data-matrix-float]')).toBeInTheDocument()
      expect(screen.queryByRole('img', { name: /at most 4 at once/ })).toBeNull()
      fireEvent.click(sum)
      const chart = screen.getByRole('img', { name: 'Subagents at work each minute of the last hour, at most 4 at once' })
      expect(row.contains(chart)).toBe(false)
      const opened = screen.getByRole('button', { name: '1 working · peak 4' })
      expect(opened).toHaveAttribute('aria-expanded', 'true')
      expect(row.contains(opened)).toBe(false)
      expect(opened.closest('[data-hero-hourbox]')).toContainElement(chart)
      fireEvent.click(opened)
      expect(screen.queryByRole('img', { name: /at most 4 at once/ })).toBeNull()
      expect(within(row).getByRole('button', { name: '1 working · peak 4' })).toHaveAttribute('aria-expanded', 'false')
      // A face opens its subagent in Now's tree.
      fireEvent.click(faces[3]!)
      expect(await screen.findByRole('list', { name: 'Latest steps' })).toBeInTheDocument()
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  // Two rows of four at most, so the grid is never taller than the portrait:
  // eight faces fit, past eight seven and a +N tile.
  it('draws two rows of faces at most, seven and a +N tile past eight, each face fixed to its subagent', async () => {
    const work = (ids: number[]) => ({
      working: ids.map((i) => ({ agent_id: `w${i}`, agent_type: 'Explore', tool_calls: 1, started_at: i, last_at: i, running: true, asking: false })),
      finished: 0,
    }) as SubagentsNow
    h.subagents = work(Array.from({ length: 11 }, (_, i) => i))
    try {
      show(agent({ live_subagents: 11 }))
      const grid = await screen.findByRole('group', { name: 'Subagents, and 4 more working' })
      expect(grid.querySelectorAll('[data-matrix-face]')).toHaveLength(7)
      expect(grid.querySelector('[data-matrix-more]')).toHaveTextContent('+4')
      const faceOf = () => new Map(Array.from(document.querySelectorAll('[data-matrix-face]')).map((b) => [b.getAttribute('data-matrix-face'), b.querySelector('svg')!.getAttribute('data-face')]))
      const before = faceOf()
      cleanup()
      // The daemon sends them in another order, two gone: no one changes face.
      h.subagents = work([7, 3, 5, 1, 0, 2, 4, 6, 8])
      show(agent({ live_subagents: 9 }))
      await screen.findByRole('group', { name: 'Subagents, and 2 more working' })
      for (const [id, face] of faceOf()) expect(face).toBe(before.get(id))
      cleanup()
      // Eight working fill the two rows with no +N.
      h.subagents = work(Array.from({ length: 8 }, (_, i) => i))
      show(agent({ live_subagents: 8 }))
      const full = await screen.findByRole('group', { name: 'Subagents' })
      expect(full.querySelectorAll('[data-matrix-face]')).toHaveLength(8)
      expect(full.querySelector('[data-matrix-more]')).toBeNull()
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  it('draws only the agent’s portrait and the figures when the session had no subagent', async () => {
    h.subagents = { working: [], finished: 0, hour: { start: now - 59 * 60_000, step_ms: 60_000, counts: Array(60).fill(0), peak: 0 } } as SubagentsNow
    try {
      show(agent())
      await screen.findByRole('region', { name: 'Recent tool calls' })
      const pics = document.querySelector('[data-hero-pics]') as HTMLElement
      expect(within(pics).getByRole('button', { name: "Change this session's face" })).toBeInTheDocument()
      expect(pics.querySelector('[data-hero-matrix]')).toBeNull()
      expect(document.querySelector('[data-hero-fig]')).toBeInTheDocument()
      expect(document.querySelector('[data-hero-count]')).toBeNull()
      expect(screen.queryByRole('group', { name: 'How the subagents are drawn' })).toBeNull()
      expect(document.querySelector('[data-hero-head] [data-hero-agent]')).toBeNull()
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  // At most three looks (owner), the matrix first and the default; the
  // viewer's pick is kept, and a stored crew reads as the matrix.
  it('switches between the three looks and remembers the choice', async () => {
    h.subagents = crowd(hourOf())
    try {
      show(agent({ live_subagents: 1 }))
      const looks = await screen.findByRole('group', { name: 'How the subagents are drawn' })
      expect(within(looks).getAllByRole('button').map((b) => b.getAttribute('aria-label'))).toEqual(['Matrix', 'Faces as chips', 'Strip'])
      expect(within(looks).getByRole('button', { name: 'Matrix' })).toHaveAttribute('aria-pressed', 'true')
      fireEvent.click(within(looks).getByRole('button', { name: 'Strip' }))
      expect(document.querySelector('[data-hero-strip]')).toBeInTheDocument()
      expect(document.querySelector('[data-hero-matrix]')).toBeNull()
      // Out of the matrix the small mark is back on the name row, the only one.
      expect(document.querySelector('[data-hero-head] [data-hero-agent]')).toBeInTheDocument()
      expect(document.querySelectorAll('[data-hero-agent]')).toHaveLength(1)
      expect(localStorage.getItem(SUBAGENT_LOOK_KEY)).toBe('strip')
      fireEvent.click(within(screen.getByRole('group', { name: 'How the subagents are drawn' })).getByRole('button', { name: 'Matrix' }))
      expect(document.querySelector('[data-hero-matrix]')).toBeInTheDocument()
      expect(document.querySelector('[data-hero-strip]')).toBeNull()
      expect(localStorage.getItem(SUBAGENT_LOOK_KEY)).toBe('matrix')
      // Read again from storage, as a new window would: the dropped crew is the matrix.
      cleanup()
      localStorage.setItem(SUBAGENT_LOOK_KEY, 'crew')
      resetSubagentLookForTest()
      show(agent({ live_subagents: 1 }))
      await waitFor(() => expect(document.querySelector('[data-hero-matrix]')).toBeInTheDocument())
    } finally {
      h.subagents = { working: [], finished: 0 }
    }
  })

  it('still waits on a permission prompt while background agents work', async () => {
    h.permission = { id: 'p1', tool: 'Bash', detail: 'rm -rf out', since: iso(2_000), agent_id: 'a1', agent_type: 'general-purpose' }
    try {
      show(agent({ live_subagents: 1, activity: { phrase: 'waiting on background work · 1 agent', at: iso(1_000), health: 'working', background: 1 } }))
      const nowCard = screen.getByRole('region', { name: 'Now' })
      expect(await within(nowCard).findByText('Subagent (general-purpose) wants to run Bash')).toBeInTheDocument()
      expect(screen.getByRole('status')).toHaveTextContent('Waiting on you')
    } finally {
      h.permission = null
    }
  })

  // "feat/app-one-tab-strip …nt-a874ec5240fb37a9d" said neither which
  // project nor, cut from the left, which folder (owner, 2026-10-09); and
  // "caprock" over "caprock" said the same thing twice (owner, 2026-10-29).
  it('names the session once, the project only when it differs, a branch only off the default, the path on hover', () => {
    const inspector = (p: Partial<SessionSummary>) => render(<Inspector session={agent(p)} project={{ name: 'caprock', default_branch: 'master' }} sessionId="s1" hasPermission={false} onClose={() => {}} onDetach={() => {}} />)
    const { unmount } = inspector({ cwd: '/u/dev/caprock', repo_root: '/u/dev/caprock', project: 'caprock', git_branch: 'master' })
    const place = screen.getByLabelText('Project caprock')
    expect(place).toHaveTextContent(/^caprock$/)
    expect(place).toHaveAttribute('title', '/u/dev/caprock')
    expect(screen.getByRole('heading', { name: 'Fix the login bug' })).toBeInTheDocument()
    unmount()
    const again = inspector({ cwd: '/u/dev/caprock/.claude/worktrees/agent-a1', repo_root: '/u/dev/caprock', project: 'caprock', git_branch: 'feat/x' })
    const other = screen.getByLabelText('Project caprock, branch feat/x')
    expect(other).toHaveTextContent('caprockfeat/x')
    expect(other).not.toHaveTextContent('agent-a1')
    expect(other).toHaveAttribute('title', '/u/dev/caprock/.claude/worktrees/agent-a1')
    again.unmount()
    // Named after its project: the name once, no place line on the default branch.
    inspector({ cwd: '/u/dev/caprock', repo_root: '/u/dev/caprock', project: 'caprock', git_branch: 'master', title: 'caprock' })
    expect(screen.getAllByText('caprock')).toHaveLength(1)
    expect(screen.queryByLabelText(/^Project caprock/)).toBeNull()
  })

  it('leaves a shell tab the plain inspector', () => {
    show(agent({ kind: 'shell' }))
    expect(screen.getByRole('heading', { name: 'Inspector' })).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Spend' })).toBeNull()
  })
})

describe('the figures beside the agent', () => {
  // A change in a session's panel is kept as that session's own layout (lib/inspectorlayout).
  const stored = () => (ownLayout('s1')?.spend ?? {}) as Partial<SpendPrefs>
  const lines = () => Array.from(document.querySelectorAll('[data-hero-line]')).map((d) => d.getAttribute('data-hero-line'))

  it('shows burn rate big, then tokens and cost as two short lines', () => {
    show(agent())
    expect(document.querySelector('[data-headline]')).toHaveAttribute('data-headline', 'burn')
    expect(lines()).toEqual(['tokens', 'cost'])
    const tok = screen.getByRole('button', { name: /^Tokens 950\.1k\. Choose what this line shows/ })
    expect(tok).toHaveTextContent('950.1k')
    expect(tok).toHaveTextContent('tok')
    // Short, on one line each: no wrapping inside a line.
    expect(tok.className).toMatch(/\bwhitespace-nowrap\b/)
    expect(tok.className).toMatch(/text-\[12px\]/)
  })

  it('lets each of the three pick its metric, swaps rather than repeats, and remembers them', () => {
    const { unmount } = show(agent({ started_at: now - 72 * 60_000, worked_at: now }))
    fireEvent.click(screen.getByRole('button', { name: /Headline: Burn rate/ }))
    const big = screen.getByRole('menu', { name: 'Headline figure' })
    // The same list for all three, with the ones another figure shows marked.
    expect(within(big).getAllByRole('menuitemradio')).toHaveLength(8)
    expect(within(big).getByRole('menuitemradio', { name: /Tokens/ })).toHaveTextContent('Tokens · shown')
    expect(within(big).getByRole('menuitemradio', { name: /Tokens/ })).toHaveAttribute('title', 'Shown as the line under it: picking it swaps the two')
    fireEvent.click(within(big).getByRole('menuitemradio', { name: /Tokens/ }))
    // Tokens was the first line: it and burn rate swap.
    expect(screen.getByLabelText('Tokens 950.1k')).toBeInTheDocument()
    expect(lines()).toEqual(['burn', 'cost'])
    fireEvent.click(screen.getByRole('button', { name: /^Burn rate .*Choose what this line shows/ }))
    const line = screen.getByRole('menu', { name: 'What line 1 shows' })
    expect(within(line).getByRole('menuitemradio', { name: /Burn rate/ })).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(within(line).getByRole('menuitemradio', { name: /Time working/ }))
    expect(lines()).toEqual(['time', 'cost'])
    expect(screen.getByRole('button', { name: /^Time working 1h 12m\./ })).toBeInTheDocument()
    expect(screen.queryByRole('menu')).toBeNull()
    expect(stored().hero).toEqual(['tokens', 'time', 'cost'])
    unmount()
    resetSpendPrefsForTest()
    resetPanelLayoutsForTest()
    show(agent())
    expect(screen.getByLabelText('Tokens 950.1k')).toBeInTheDocument()
    expect(lines()).toEqual(['time', 'cost'])
  })

  it('keeps an older stored headline as the big figure', () => {
    localStorage.setItem('caprock.app.cockpit.spend', JSON.stringify({ headline: 'turns' }))
    show(agent())
    expect(screen.getByLabelText('Turns 12')).toBeInTheDocument()
    expect(lines()).toEqual(['burn', 'tokens'])
  })

  // The two smaller figures stand under the big one at any width, never
  // among the subagent chips.
  it('keeps the two lines under the big figure at any width', () => {
    for (const w of [291, 447]) {
      vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(w)
      const { unmount } = show(agent())
      const fig = document.querySelector('[data-hero-fig]')!
      const sec = fig.querySelector('[data-hero-sec]')!
      expect(fig.querySelector('[data-headline]')!.compareDocumentPosition(sec) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
      expect(within(sec as HTMLElement).getAllByRole('button', { name: /Choose what this line shows/ })).toHaveLength(2)
      expect(document.querySelector('[data-hero-chips]')!.contains(sec)).toBe(false)
      unmount()
      vi.restoreAllMocks()
    }
  })
})

describe('the spend details', () => {
  const spend = () => screen.getByRole('region', { name: 'Spend' })
  // A change in a session's panel is kept as that session's own layout (lib/inspectorlayout).
  const stored = () => (ownLayout('s1')?.spend ?? {}) as Partial<SpendPrefs>
  const slots = () => Array.from(spend().querySelectorAll('[data-slot]')).map((d) => d.getAttribute('data-slot'))
  // Whose spend: the ▾ at the right of the line under the header, a menu of two.
  const whoseButton = () => within(spend()).getByRole('button', { name: /\. Choose whose spend$/ })
  const pickWhose = (name: 'This session' | 'All sessions') => {
    fireEvent.click(whoseButton())
    fireEvent.click(within(spend()).getByRole('menu', { name: 'Whose spend' }).querySelector(`[role="menuitemradio"]:nth-child(${name === 'This session' ? 1 : 2})`)!)
  }

  it('opens on the session’s chart by default, folds to a strip of bars and figures, and remembers it', async () => {
    const { unmount } = await act(async () => show(agent({ started_at: now - 72 * 60_000, worked_at: now })))
    expect(spend()).toHaveAttribute('data-spend-view', 'chart')
    expect(within(spend()).getByRole('button', { name: 'Chart' })).toHaveAttribute('aria-pressed', 'true')
    expect(within(spend()).getByRole('group', { name: /^Spend by .*, since start · this session$/ })).toBeInTheDocument()
    expect(spend().querySelector('[data-spend-total]')).toHaveTextContent('$1.84')
    const toggle = within(spend()).getByRole('button', { name: /^Spend$/ })
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    fireEvent.click(toggle)
    // The chart's metric first, then the next two the session carries.
    expect(within(spend()).getByRole('button', { name: 'Spend $1.84 · 950.1k tok · 12 turns' })).toHaveAttribute('aria-expanded', 'false')
    expect(within(spend()).queryByRole('group', { name: 'Spend view' })).toBeNull()
    expect(stored()).toMatchObject({ folded: true })
    unmount()
    resetSpendPrefsForTest()
    resetPanelLayoutsForTest()
    show(agent())
    const strip = spend().querySelector('[data-spend-folded]')
    expect(strip).toHaveTextContent(/\$1\.84/)
    expect([...strip!.querySelectorAll('[data-fold-fig]')].map((e) => e.getAttribute('data-fold-fig'))).toEqual(['cost', 'tokens', 'turns'])
  })

  it('switches what the bars measure from the ▾, and puts that figure first when folded', async () => {
    await act(async () => show(agent()))
    // Under Now and under the context and the plan.
    const after = (a: Element, b: Element) => !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING)
    expect(after(screen.getByRole('region', { name: 'Now' }), spend())).toBe(true)
    expect(after(screen.getByRole('region', { name: 'Context' }), spend())).toBe(true)
    fireEvent.click(within(spend()).getByRole('button', { name: /^The bars show cost/ }))
    const menu = within(spend()).getByRole('menu', { name: 'What the bars show' })
    expect(within(menu).getAllByRole('menuitemradio').map((b) => b.textContent?.split(/[$\d—]/)[0])).toEqual(['Cost', 'Burn rate', 'Tokens', 'Turns'])
    fireEvent.click(within(menu).getByRole('menuitemradio', { name: /^Tokens/ }))
    expect(stored()).toMatchObject({ chartBy: 'tokens' })
    expect(spend().querySelector('[data-spend-time]')).toHaveAttribute('data-metric', 'tokens')
    expect(spend().querySelector('[data-spend-total]')).toHaveTextContent('950.1k')
    fireEvent.click(within(spend()).getByRole('button', { name: /^Spend$/ }))
    expect(within(spend()).getByRole('button', { name: 'Spend 950.1k tok · $1.84 · 12 turns' })).toBeInTheDocument()
  })

  it('opens a choice stored before the chart was the default on the chart, once', async () => {
    localStorage.setItem('caprock.app.cockpit.spend', JSON.stringify({ folded: true, headline: 'cost', view: 'numbers', period: '7d' }))
    h.summaries = { '7d': { range: '7d', cost_usd: 84.5, tokens_in: 0, cache_read: 0, cache_write: 0, savings: { hit_rate: 0 }, projects: [] } as unknown as Summary }
    const { unmount } = await act(async () => show(agent()))
    expect(spend()).toHaveAttribute('data-spend-view', 'chart')
    // A stored period served every tab; each tab opens on its session now.
    expect(spend()).toHaveAttribute('data-spend-scope', 'session')
    expect(spend()).toHaveAttribute('data-spend-period', 'whole')
    // A pick after that holds.
    showNumbers()
    expect(stored()).toMatchObject({ view: 'numbers' })
    unmount()
    resetSpendPrefsForTest()
    resetPanelLayoutsForTest()
    await act(async () => { show(agent()) })
    expect(spend()).toHaveAttribute('data-spend-view', 'numbers')
  })

  it('remembers Numbers, and never repeats a figure beside the agent there', async () => {
    const { unmount } = await act(async () => show(agent()))
    showNumbers()
    expect(spend()).toHaveAttribute('data-spend-view', 'numbers')
    expect(within(spend()).getByRole('button', { name: 'Numbers' })).toHaveAttribute('aria-pressed', 'true')
    // Spent, burn rate and tokens are beside the agent already: the slots show the next ones.
    expect(slots()).toEqual(['last', 'time', 'cache'])
    expect(spend().querySelector('[data-spend-time]')).toBeNull()
    expect(stored().view).toBe('numbers')
    unmount()
    resetSpendPrefsForTest()
    resetPanelLayoutsForTest()
    show(agent())
    expect(spend()).toHaveAttribute('data-spend-view', 'numbers')
  })

  it('reads the figures and the chart from the session, then from each range’s summary', async () => {
    h.summaries = {
      '7d': { range: '7d', cost_usd: 84.5, tokens_in: 1_000, cache_read: 9_000, cache_write: 0, turns: 30, tool_calls: 90, savings: { hit_rate: 0.9 }, projects: [{ project: 'a', spark: { from_ms: 0, width_ms: 86_400_000, cost: [1, 0, 2], tokens: [] } }, { project: 'b', spark: { from_ms: 0, width_ms: 86_400_000, cost: [0, 3, 1], tokens: [] } }] } as unknown as Summary,
      '30d': { range: '30d', cost_usd: 310, tokens_in: 0, cache_read: 0, cache_write: 0, savings: { hit_rate: 0 }, projects: [] } as unknown as Summary,
    }
    const today = { ...summary, range: 'today', cost_usd: 12.25, tokens_in: 500, cache_read: 1_500, cache_write: 0, savings: { hit_rate: 0.75 }, projects: [] } as unknown as Summary
    await act(async () => { show(agent(), today) })
    showNumbers()
    const fig = (name: RegExp) => within(spend()).getByLabelText(name)
    expect(fig(/^Cache hit rate, since start · this session/)).toHaveTextContent('95%')
    // Whose is said in words on its ▾, the period with it in its name.
    expect(whoseButton()).toHaveTextContent('this session')
    expect(whoseButton()).toHaveAccessibleName('Since start · this session. Choose whose spend')
    fireEvent.click(whoseButton())
    const menu = within(spend()).getByRole('menu', { name: 'Whose spend' })
    expect(within(menu).getAllByRole('menuitemradio').map((b) => [b.textContent, b.getAttribute('aria-checked')])).toEqual([['This session', 'true'], ['All sessions', 'false']])
    fireEvent.click(whoseButton())
    expect(within(spend()).queryByRole('menu', { name: 'Whose spend' })).toBeNull()
    expect(within(spend()).getByRole('button', { name: 'Since start' })).toHaveAttribute('aria-pressed', 'true')
    // The header holds when and the view; whose left it for the line under it.
    const head = spend().querySelector('[data-spend-head]')!
    expect(within(head as HTMLElement).getByRole('group', { name: 'Period: Since start · this session' })).toHaveTextContent(/^starttoday7d30d$/)
    expect(head.querySelector('[data-spend-whose]')).toBeNull()
    pickWhose('All sessions')
    // All sessions has no whole span: it opens on today, and offers no whole.
    expect(within(spend()).getByRole('button', { name: 'Today' })).toHaveAttribute('aria-pressed', 'true')
    expect(within(spend()).queryByRole('button', { name: 'Since start' })).toBeNull()
    // Today is the summary the window already holds: no extra request. A
    // Caprock-wide figure is not the ones beside the agent, so Spent is back.
    expect(slots()).toEqual(['cost', 'tokens', 'cache'])
    expect(fig(/^Spent, today · all sessions/)).toHaveTextContent('$12.25')
    expect(whoseButton()).toHaveTextContent('all sessions')
    expect(fig(/^Cache hit rate, today/)).toHaveTextContent('75%')
    expect(h.summaryAsked).toEqual([])
    await act(async () => { fireEvent.click(within(spend()).getByRole('button', { name: 'Last 7 days' })) })
    expect(h.summaryAsked).toEqual(['7d'])
    expect(fig(/^Spent, 7 days/)).toHaveTextContent('$84.50')
    // Numbers draws 1,000 and up with two decimals and a multiplier.
    expect(fig(/^Tokens, 7 days/)).toHaveTextContent('10.00k')
    expect(fig(/^Cache hit rate, 7 days/)).toHaveTextContent('90%')
    // The chart: the projects' sparks summed bucket by bucket, [1, 3, 3].
    fireEvent.click(within(spend()).getByRole('button', { name: 'Chart' }))
    const chart = within(spend()).getByRole('group', { name: 'Spend by 1 day, 7 days · all sessions' })
    expect(chart.querySelectorAll('rect')).toHaveLength(3)
    expect(chart.querySelector('[data-spend-total]')).toHaveTextContent('$84.50')
    // At rest the total; a step reads the newest stretch with spend in its place.
    expect(chart.querySelector('[data-spend-readout]')).toBeNull()
    fireEvent.keyDown(chart, { code: 'ArrowRight', key: 'ArrowRight' })
    expect(chart.querySelector('[data-spend-readout]')).toHaveTextContent('$3.00')
    expect(chart.querySelector('[data-spend-total]')).toBeNull()
    await act(async () => { fireEvent.click(within(spend()).getByRole('button', { name: 'Last 30 days' })) })
    // No spark in the range: it says so, never an empty line.
    expect(spend().querySelector('[data-spend-empty]')).toHaveTextContent('no spend by time to draw')
    expect(within(spend()).queryByRole('group', { name: /^Spend by/ })).toBeNull()
    showNumbers()
    expect(fig(/^Spent, 30 days/)).toHaveTextContent('$310.00')
    // No input in the range: no cache rate, a dash rather than a zero.
    expect(fig(/^Cache hit rate, 30 days/)).toHaveTextContent('—')
    expect(stored()).toMatchObject({ view: 'numbers' })
    expect(stored()).not.toHaveProperty('period')
  })

  it('lays the numbers out to shrink: min-w-0 down the chain, three equal columns', async () => {
    await act(async () => { show(agent()) })
    showNumbers()
    const block = spend().querySelector('[data-spend-numbers]')!
    expect(block.className).toMatch(/\bmin-w-0\b/)
    expect(block.className).toMatch(/grid-cols-\[minmax\(0,1fr\)\]/)
    const dl = block.querySelector('dl')!
    expect(dl.className).toMatch(/\bgrid-cols-3\b/)
    expect(dl.className).toMatch(/\bmin-w-0\b/)
    for (const d of Array.from(dl.children)) expect(d.className).toMatch(/\bmin-w-0\b/)
    for (const dd of Array.from(dl.querySelectorAll('dd'))) expect(dd.className).toMatch(/\btruncate\b/)
  })

  it('lets each figure pick what it shows, swaps rather than repeats, and remembers it', async () => {
    await act(async () => { show(agent({ started_at: now - 72 * 60_000, worked_at: now })) })
    showNumbers()
    const menuOf = (i: number) => fireEvent.click(within(spend()).getAllByRole('button', { name: /Choose what this figure shows/ })[i]!)
    menuOf(0)
    const menu = within(spend()).getByRole('menu', { name: 'What figure 1 shows' })
    // The figures beside the agent are not offered again for the session.
    for (const name of [/Spent/, /Burn rate/, /Tokens/]) expect(within(menu).getByRole('menuitemradio', { name })).toBeDisabled()
    expect(within(menu).getByRole('menuitemradio', { name: /Last call/ })).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(within(menu).getByRole('menuitemradio', { name: /Turns/ }))
    expect(slots()).toEqual(['turns', 'time', 'cache'])
    expect(within(spend()).getByLabelText(/^Time working, since start · this session/)).toHaveTextContent('1h 12m')
    // Picking what another figure shows swaps the two.
    menuOf(2)
    fireEvent.click(within(spend()).getByRole('menuitemradio', { name: /Time working/ }))
    expect(slots()).toEqual(['turns', 'cache', 'time'])
    expect(stored().slots).toEqual(['turns', 'cache', 'time'])
    expect(within(spend()).queryByRole('menu')).toBeNull()
  })

  it('opens each tab on its own session, keeps a period to its tab, and says whose figures a folded strip shows', async () => {
    h.summaries = { '7d': { range: '7d', cost_usd: 84.5, tokens_in: 0, cache_read: 0, cache_write: 0, savings: { hit_rate: 0 }, projects: [] } as unknown as Summary }
    const today = { ...summary, range: 'today', cost_usd: 12.25, tokens_in: 500, cache_read: 1_500, cache_write: 0, savings: { hit_rate: 0.75 }, projects: [] } as unknown as Summary
    const one = agent()
    const two = agent({ session_id: 's2', stats: { ...agent().stats!, session_id: 's2', cost_usd: 7.5 } })
    const view = (s: SessionSummary) => <Inspector session={s} sessionId={s.session_id} hasPermission={false} onClose={() => {}} onDetach={() => {}} summary={today} />
    const { rerender } = await act(async () => render(view(one)))
    expect(spend()).toHaveAttribute('data-spend-scope', 'session')
    expect(spend()).toHaveAttribute('data-spend-period', 'whole')
    expect(spend().querySelector('[data-spend-total]')).toHaveTextContent('$1.84')
    pickWhose('All sessions')
    expect(spend()).toHaveAttribute('data-spend-scope', 'all')
    expect(spend()).toHaveAttribute('data-spend-period', 'today')
    // Another tab opens on its own agent's spend, not every session's today.
    await act(async () => { rerender(view(two)) })
    expect(spend()).toHaveAttribute('data-spend-scope', 'session')
    expect(spend()).toHaveAttribute('data-spend-period', 'whole')
    expect(spend().querySelector('[data-spend-total]')).toHaveTextContent('$7.50')
    // Folded, the strip draws the session's own bars and says so.
    fireEvent.click(within(spend()).getByRole('button', { name: /^Spend$/ }))
    const strip = () => spend().querySelector('[data-spend-folded]')!
    expect(strip().querySelector('[data-fold-period]')).toHaveTextContent(/^session$/)
    expect(strip().querySelectorAll('rect').length).toBeGreaterThan(0)
    expect(strip()).toHaveTextContent('$7.50')
    // The first tab kept its pick, and its own fold: Spend is open there
    // (lib/inspectorlayout). Folded, its strip says it is every session's.
    await act(async () => { rerender(view(one)) })
    expect(within(spend()).getByRole('button', { name: /^Spend$/ })).toHaveAttribute('aria-expanded', 'true')
    fireEvent.click(within(spend()).getByRole('button', { name: /^Spend$/ }))
    expect(strip().querySelector('[data-fold-period]')).toHaveTextContent(/^today · all$/)
    expect(strip()).toHaveTextContent('$12.25')
    expect(stored()).not.toHaveProperty('period')
  })

  it('reads this session over today, 7 or 30 days from its own calls, and says when a window has none', async () => {
    const midnight = new Date(new Date(now).getFullYear(), new Date(now).getMonth(), new Date(now).getDate()).getTime()
    const tok = { in: 100, out: 10, cache_read: 900, cache_write: 0 }
    // One call today, one three days ago, one forty days ago.
    h.calls = [
      { id: 1, ts: now - 40 * 86_400_000, cost_usd: 50, tokens: tok },
      { id: 2, ts: midnight - 3 * 86_400_000 + 3_600_000, cost_usd: 4, tokens: tok },
      { id: 3, ts: Math.max(midnight, now - 60_000), cost_usd: 0.5, tokens: tok },
    ]
    h.events = []
    await act(async () => { show(agent()) })
    const top = () => spend().querySelector('[data-spend-top]')!
    await act(async () => { fireEvent.click(within(spend()).getByRole('button', { name: 'Today' })) })
    expect(spend()).toHaveAttribute('data-spend-scope', 'session')
    expect(spend()).toHaveAttribute('data-spend-period', 'today')
    // Today's own calls by the hour, the scope saying both.
    const chart = within(spend()).getByRole('group', { name: 'Spend by 1 h, today · this session' })
    expect(chart.querySelector('[data-spend-total]')).toHaveTextContent('$0.50')
    // The top line names whose; the header's chip names when, and the ▾ says both.
    expect(top()).toHaveTextContent(/this session▾$/)
    expect(within(top() as HTMLElement).getByRole('button', { name: 'Today · this session. Choose whose spend' })).toBeInTheDocument()
    await act(async () => { fireEvent.click(within(spend()).getByRole('button', { name: 'Last 7 days' })) })
    expect(within(spend()).getByRole('group', { name: 'Spend by 1 day, 7 days · this session' }).querySelectorAll('rect')).toHaveLength(7)
    expect(spend().querySelector('[data-spend-total]')).toHaveTextContent('$4.50')
    showNumbers()
    const fig = (name: RegExp) => within(spend()).getByLabelText(name)
    expect(fig(/^Spent, 7 days · this session/)).toHaveTextContent('$4.50')
    expect(fig(/^Tokens, 7 days · this session/)).toHaveTextContent('2.00k')
    await act(async () => { fireEvent.click(within(spend()).getByRole('button', { name: 'Last 30 days' })) })
    expect(fig(/^Spent, 30 days · this session/)).toHaveTextContent('$4.50')
    // The whole session is the daemon's own figure.
    await act(async () => { fireEvent.click(within(spend()).getByRole('button', { name: 'Since start' })) })
    expect(spend()).toHaveAttribute('data-spend-period', 'whole')
    expect(spend().querySelector('[data-spend-empty]')).toBeNull()
  })

  it('says a window of the session with no calls is empty, rather than drawing zeros', async () => {
    h.calls = [{ id: 1, ts: now - 40 * 86_400_000, cost_usd: 50 }]
    h.events = []
    await act(async () => { show(agent()) })
    await act(async () => { fireEvent.click(within(spend()).getByRole('button', { name: 'Today' })) })
    expect(spend().querySelector('[data-spend-empty]')).toHaveTextContent('This session made no calls today.')
    expect(spend().querySelector('[data-spend-total]')).toBeNull()
    // With no chart to carry it, whose keeps a line of its own.
    expect(whoseButton().closest('[data-spend-whose-line]')).not.toBeNull()
    showNumbers()
    expect(spend().querySelector('[data-spend-empty]')).toHaveTextContent('This session made no calls today.')
    expect(spend().querySelector('[data-slot]')).toBeNull()
  })

  it('keeps both choices to their tab: one on all sessions over 30 days, the other on its own today', async () => {
    h.summaries = { '30d': { range: '30d', cost_usd: 310, tokens_in: 0, cache_read: 0, cache_write: 0, savings: { hit_rate: 0 }, projects: [] } as unknown as Summary }
    const one = agent()
    const two = agent({ session_id: 's2', stats: { ...agent().stats!, session_id: 's2', cost_usd: 7.5 } })
    const view = (s: SessionSummary) => <Inspector session={s} sessionId={s.session_id} hasPermission={false} onClose={() => {}} onDetach={() => {}} summary={summary} />
    const { rerender } = await act(async () => render(view(one)))
    pickWhose('All sessions')
    await act(async () => { fireEvent.click(within(spend()).getByRole('button', { name: 'Last 30 days' })) })
    await act(async () => { rerender(view(two)) })
    expect(spend()).toHaveAttribute('data-spend-scope', 'session')
    await act(async () => { fireEvent.click(within(spend()).getByRole('button', { name: 'Today' })) })
    expect([spend().getAttribute('data-spend-scope'), spend().getAttribute('data-spend-period')]).toEqual(['session', 'today'])
    await act(async () => { rerender(view(one)) })
    expect([spend().getAttribute('data-spend-scope'), spend().getAttribute('data-spend-period')]).toEqual(['all', '30d'])
    // Back to this session, the first tab keeps its 30 days.
    pickWhose('This session')
    await act(async () => {})
    expect([spend().getAttribute('data-spend-scope'), spend().getAttribute('data-spend-period')]).toEqual(['session', '30d'])
    await act(async () => { rerender(view(two)) })
    expect([spend().getAttribute('data-spend-scope'), spend().getAttribute('data-spend-period')]).toEqual(['session', 'today'])
  })

  it('draws a big figure with a multiplier in Numbers, the exact one on hover and for a screen reader', async () => {
    h.summaries = { '30d': { range: '30d', cost_usd: 7924.31, tokens_in: 13_000_000_000, cache_read: 710_000_000, cache_write: 0, savings: { hit_rate: 0.05 }, projects: [] } as unknown as Summary }
    await act(async () => { show(agent()) })
    showNumbers()
    pickWhose('All sessions')
    await act(async () => { fireEvent.click(within(spend()).getByRole('button', { name: 'Last 30 days' })) })
    const spent = within(spend()).getByLabelText('Spent, 30 days · all sessions: $7,924.31')
    expect(spent).toHaveTextContent(/^\$7\.92k$/)
    expect(spent.getAttribute('title')).toMatch(/^\$7,924\.31 · /)
    expect(within(spend()).getByLabelText(/^Tokens, 30 days · all sessions/)).toHaveTextContent(/^13\.71B$/)
  })

  it('draws the chart in the flow of the block, never over it', async () => {
    await act(async () => { show(agent()) })
    expect(within(spend()).getByRole('button', { name: 'Chart' })).toHaveAttribute('aria-pressed', 'true')
    const chart = spend().querySelector('[data-spend-time]')!
    expect(chart).toBeTruthy()
    expect(chart.className).not.toMatch(/\b(absolute|fixed)\b/)
    expect(spend().querySelector('[role="dialog"]')).toBeNull()
  })
})

describe('the headline against your usual', () => {
  // The session's burn: $0.11 over the five-minute floor, $1.32/h.
  const SHAPE = [0.003, 0.03, 0.08, 0.22, 0.56, 1, 1.65, 2.6, 3.7, 6, 22.7]
  const dist = (median: number) => ({ n: 362, q: SHAPE.map((k) => k * median) })
  const withUsual = (u: Partial<NonNullable<Summary['usual']>> | undefined) =>
    ({ ...summary, usual: u ? { days: 30, ...u } : undefined }) as Summary
  const delta = () => document.querySelector('[data-hero-fig] [data-usual]')
  const pick = (m: string) => localStorage.setItem('caprock.app.cockpit.spend', JSON.stringify({ v: 3, hero: [m, 'burn', 'cost'] }))

  it('says above, with the full sentence on hover, toned only in the top fifth', async () => {
    await act(async () => { show(agent(), withUsual({ burn: dist(0.956) })) })
    expect(delta()).toHaveTextContent('▲ 38%')
    expect(delta()).toHaveAttribute('data-usual', 'above')
    expect(delta()).toHaveAttribute('title', '38% above your usual $0.96/h (the median active session-hour, 30 days) · higher than 56% of your session-hours')
    expect(delta()!.className).toMatch(/text-fg-muted/)
  })

  it('says a far-above figure as a multiple, in amber', async () => {
    await act(async () => { show(agent(), withUsual({ burn: dist(0.293) })) })
    expect(delta()).toHaveTextContent('▲ 4.5×')
    expect(delta()!.className).toMatch(/text-warn/)
  })

  it('says near as about usual, and below with a down arrow', async () => {
    let unmount = () => {}
    await act(async () => { unmount = show(agent(), withUsual({ burn: dist(1.27) })).unmount })
    expect(delta()).toHaveTextContent('≈ usual')
    expect(delta()).toHaveAttribute('data-usual', 'near')
    unmount()
    await act(async () => { show(agent(), withUsual({ burn: dist(2.93) })) })
    expect(delta()).toHaveTextContent('▼ 55%')
    expect(delta()).toHaveAttribute('data-usual', 'below')
  })

  it('shows nothing, and moves nothing, with no history yet', () => {
    show(agent(), withUsual(undefined))
    expect(delta()).toBeNull()
    expect(document.querySelector('[data-usual-on]')).toBeNull()
    expect(screen.getByRole('button', { name: /Headline: Burn rate/ })).toBeInTheDocument()
  })

  it('compares tokens with your median session', () => {
    pick('tokens')
    show(agent(), withUsual({ tokens: dist(688_478) }))
    expect(delta()).toHaveTextContent('▲ 38%')
    expect(delta()!.getAttribute('title')).toMatch(/^38% above your median session, 688\.5k tokens \(30 days\) · already more than 56% of your sessions$/)
  })

  it('compares the cache rate in points, and steps the long name down beside it', () => {
    pick('cache')
    show(agent(), withUsual({ cache: 97.4 }))
    expect(delta()).toHaveTextContent('▼ 2 pts')
    expect(delta()).toHaveAttribute('title', '2 pts below your 30-day hit rate of 97.4%')
    const row = document.querySelector('[data-usual-on]')!
    expect(row.querySelector('[data-label-long]')).toHaveTextContent('cache hit rate')
    expect(row.querySelector('[data-label-short]')).toHaveTextContent('cache')
  })
})

describe('a session sharing its checkout', () => {
  it('says so on one line, a warning when both edited the same file', async () => {
    h.overlap = { window_minutes: 30, sessions: { s1: { checkout: '/w', with: [{ session_id: 's2', name: 'Router', name_source: 'name', started_at: 5, files: ['/w/internal/session.go'] }] } } }
    show(agent())
    const chip = await screen.findByText('1 file touched by both')
    expect(chip.parentElement!.getAttribute('aria-label')).toMatch(/Router[\s\S]*internal\/session\.go/)
    fireEvent.focus(chip.parentElement!)
    expect(await screen.findByRole('tooltip')).toHaveTextContent('internal/session.go')
    h.overlap = { window_minutes: 30, sessions: {} }
  })

  it('shows nothing for an ended session', async () => {
    h.overlap = { window_minutes: 30, sessions: { s1: { checkout: '/w', with: [{ session_id: 's2', name: 'Router', name_source: 'name', started_at: 5, files: [] }] } } }
    show(agent({ status: 'ended' }))
    await act(async () => {})
    expect(screen.queryByText(/shares checkout/)).not.toBeInTheDocument()
    h.overlap = { window_minutes: 30, sessions: {} }
  })
})

describe('the recent tool calls', () => {
  const pre = (id: number, agoMs: number, tool: string, input: unknown, use: string): Event =>
    ({ id, ts: iso(agoMs), session_id: 's1', source: 'hook', kind: 'tool.pre', tool, payload: { tool_use_id: use, tool_input: input } })
  const post = (id: number, agoMs: number, tool: string, use: string, extra: Record<string, unknown> = {}): Event =>
    ({ id, ts: iso(agoMs), session_id: 's1', source: extra.is_error ? 'transcript' : 'hook', kind: 'tool.post', tool, payload: { tool_use_id: use, ...extra } })

  // "Honestly gives little information — the indicators say nothing, the
  // time is clear, OK" (owner, 2026-10-14, translated).
  it('says how each call ended, what it acted on, and folds repeats', async () => {
    h.events = [
      pre(1, 600_000, 'Bash', { command: 'S=/tmp/claude-501/x/scratchpad python3 /tmp/claude-501/x/scratchpad/shots.py --out a' }, 'a'),
      post(2, 599_700, 'Bash', 'a'),
      pre(3, 300_000, 'Read', { file_path: '/w/ui/src/lib/cockpit.ts' }, 'b'),
      post(4, 299_900, 'Read', 'b'),
      pre(5, 290_000, 'Read', { file_path: '/w/ui/src/lib/cockpit.ts' }, 'c'),
      post(6, 289_900, 'Read', 'c'),
      pre(7, 280_000, 'Read', { file_path: '/w/ui/src/lib/cockpit.ts' }, 'd'),
      post(8, 279_900, 'Read', 'd'),
      pre(9, 120_000, 'Bash', { command: 'cd /w && go test ./internal/api', description: 'Run the API tests' }, 'e'),
      post(10, 80_000, 'Bash', 'e', { is_error: true, tool_response: 'Exit code 1\nFAIL github.com/x/internal/api' }),
      pre(11, 2_000, 'Edit', { file_path: '/w/internal/session.go' }, 'f'),
    ]
    show(agent())
    const list = screen.getByRole('region', { name: 'Recent tool calls' })
    await within(list).findByText('internal/session.go')
    const rows = within(list).getAllByRole('listitem')
    expect(rows).toHaveLength(4)
    const [edit, test, read, shot] = rows
    // Running now: green elapsed time.
    expect(edit).toHaveAttribute('data-tool-row', 'running')
    // A failure: its exit code, the program and what it ran, not the cd.
    expect(test).toHaveAttribute('data-tool-row', 'failed')
    expect(test!.querySelector('[data-tool-target]')).toHaveTextContent(/^go test \.\/internal\/api$/)
    expect(test!.querySelector('[data-tool-outcome]')).toHaveTextContent('exit 1')
    expect(test!.querySelector('[data-tool-age]')).toHaveTextContent('1m')
    expect(test).toHaveAttribute('title', expect.stringContaining('Run the API tests'))
    // Three reads of one file in a row: one row, ×3, relative to the folder, a quiet ✓.
    expect(read!.querySelector('[data-tool-target]')).toHaveTextContent(/^ui\/src\/lib\/cockpit\.ts$/)
    expect(read!.querySelector('[data-tool-repeat]')).toHaveTextContent('×3')
    expect(read!.querySelector('[data-tool-outcome]')).toHaveTextContent('✓')
    expect(read!.querySelector('[data-tool-outcome]')).toHaveAttribute('aria-label', 'succeeded in 0.1s')
    // The variable assignment ahead of the program is not the target.
    expect(shot!.querySelector('[data-tool-target]')).toHaveTextContent(/^python3 …\/scratchpad\/shots\.py$/)
    expect(shot).not.toHaveTextContent('S=/tmp')
    // No bar; the heading says what the total counts, and the failures.
    expect(list.querySelector('[role="meter"]')).toBeNull()
    expect(list.querySelector('[data-tools-total]')).toHaveTextContent('40 this session')
    expect(list.querySelector('[data-tools-failed]')).toHaveTextContent('1 failed')
  })

  it('shows a slow call’s duration and a quick one’s tick', async () => {
    show(agent())
    const list = screen.getByRole('region', { name: 'Recent tool calls' })
    await within(list).findByText('Edit')
    const bash = within(list).getAllByRole('listitem')[1]!
    expect(bash).toHaveAttribute('data-tool-row', 'slow')
    expect(bash.querySelector('[data-tool-outcome]')).toHaveTextContent('38s')
  })
})

// The subagents merged into Now as one tree (owner, 2026-11-23, picked
// from a clickable mockup): a header, an entry each, the finished folded,
// Rows or Cards.
describe('Now’s subagent tree', () => {
  const one = (): SubagentsNow => ({
    working: [{ agent_id: 'a1', agent_type: 'Explore', description: 'Map the store', tool_calls: 4, started_at: now - 125_000, last_at: now - 1_000, tool: 'Read', detail: 'a.go', tool_at: now - 3_000, running: true, asking: false, cost_usd: 0.42 }],
    finished: 1,
    recent: [{ agent_id: 'd1', agent_type: 'Plan', description: 'Find the disk readers', tool_calls: 9, started_at: now - 900_000, stopped_at: now - 600_000, cost_usd: 14.19 }],
    cost_usd: 14.61,
  })
  afterEach(() => { localStorage.removeItem(NOW_VIEW_KEY); resetNowViewForTest(); h.subagents = { working: [], finished: 0 } })

  it('is one header in Now, open while any works, that folds the tree; the old section is gone', async () => {
    h.subagents = one()
    show(agent({ live_subagents: 1 }))
    const section = await nowTree()
    expect(screen.queryByRole('region', { name: 'Subagents' })).toBeNull()
    const head = within(section).getByRole('button', { name: /^Subagents · 1/ })
    expect(head).toHaveAttribute('aria-expanded', 'true')
    // The working one's cost, not every subagent's $14.61 over the session.
    expect(head.querySelector('[data-agents-figures]')).toHaveTextContent(/^\$0\.42 · 2m 0\ds$/)
    expect(head).toHaveAttribute('title', expect.stringContaining('over its whole life: $14.61'))
    // Nothing else opens on its own.
    expect(entries(section).every((e) => e.querySelector('[aria-expanded]')?.getAttribute('aria-expanded') === 'false')).toBe(true)
    expect(within(section).getByRole('button', { name: /1 done · Find the disk readers/ })).toHaveAttribute('aria-expanded', 'false')
    fireEvent.click(head)
    expect(head).toHaveAttribute('aria-expanded', 'false')
    expect(within(section).queryByRole('list', { name: 'Subagents' })).toBeNull()
    fireEvent.click(head)
    expect(within(section).getByRole('list', { name: 'Subagents' })).toBeInTheDocument()
  })

  it('is closed when only finished ones are left', async () => {
    h.subagents = { ...one(), working: [] }
    show(agent())
    const section = await screen.findByRole('region', { name: 'Now' })
    const head = await within(section).findByRole('button', { name: /^Subagents · 1 done/ })
    expect(head).toHaveAttribute('aria-expanded', 'false')
    // None works: the lifetime sum, saying whose (owner, 2026-10-22: "1
    // finished $2,549.54" read as one subagent's cost).
    expect(head.querySelector('[data-agents-figures]')).toHaveTextContent(/^\$14\.61 this session$/)
    fireEvent.click(head)
    expect(within(section).getByRole('button', { name: /1 done · Find the disk readers/ })).toHaveTextContent('$14.19')
  })

  it('switches between Cards and Rows in Now’s header, and remembers it', async () => {
    h.subagents = one()
    const { unmount } = show(agent({ live_subagents: 1 }))
    const section = await nowTree()
    const toggle = within(section).getByRole('group', { name: 'How Now draws its subagents' })
    // Cards by default: the rows the Subagents section drew, Show ▾ beside.
    expect(within(toggle).getByRole('button', { name: 'Cards' })).toHaveAttribute('aria-pressed', 'true')
    expect(section.querySelector('[data-now-agents]')).toHaveAttribute('data-view', 'cards')
    expect(within(entries(section)[0]!).getByLabelText('Explore')).toHaveTextContent('E')
    expect(within(section).getByRole('button', { name: /^Show: Cost\./ })).toBeInTheDocument()
    fireEvent.click(within(toggle).getByRole('button', { name: 'Rows' }))
    expect(section.querySelector('[data-now-agents]')).toHaveAttribute('data-view', 'rows')
    expect(localStorage.getItem(NOW_VIEW_KEY)).toBe('rows')
    // A row: a dot, the phrase, the tool, cost · time; no Show menu.
    const row = entries(section)[0]!
    expect(row.querySelector('[data-dot]')).toBeInTheDocument()
    expect(row).toHaveTextContent(/Map the store.*Read.*\$0\.42 · 2m 0\ds/)
    expect(within(section).queryByRole('button', { name: /^Show: / })).toBeNull()
    // Opened in place, the same steps as a card.
    fireEvent.click(within(row).getByRole('button', { name: /Map the store/ }))
    expect(await within(row).findByRole('list', { name: 'Latest steps' })).toHaveTextContent('Reada.go')
    // A fresh page reads the choice back.
    unmount()
    resetNowViewForTest()
    show(agent({ live_subagents: 1 }))
    const again = await nowTree()
    expect(again.querySelector('[data-now-agents]')).toHaveAttribute('data-view', 'rows')
  })

  it('folds with Now, and a chip unfolds Now to open its entry', async () => {
    h.subagents = one()
    localStorage.setItem(SUBAGENT_LOOK_KEY, 'chips')
    resetSubagentLookForTest()
    try {
      show(agent({ live_subagents: 1 }))
      const section = await nowTree()
      fireEvent.click(within(section).getByRole('button', { name: 'Now' }))
      expect(document.querySelector('[data-fold="now"]')).toHaveAttribute('data-folded')
      expect(ownLayout('s1')?.looks).toMatchObject({ now: 'compact' })
      fireEvent.click(await screen.findByRole('button', { name: /Map the store.*Open/ }))
      expect(document.querySelector('[data-fold="now"]')).not.toHaveAttribute('data-folded')
      const entry = section.querySelector('[data-subagent="a1"]')!
      expect(entry.querySelector('button[aria-expanded]')).toHaveAttribute('aria-expanded', 'true')
    } finally {
      localStorage.removeItem(SUBAGENT_LOOK_KEY)
      resetSubagentLookForTest()
    }
  })

  it('makes the header the Now card while background agents work after the turn', async () => {
    h.subagents = one()
    show(agent({ live_subagents: 1, activity: { phrase: 'waiting on background work · 1 agent', at: iso(1_000), health: 'working', background: 1 } }))
    const section = await nowTree()
    const head = section.querySelector('[data-agents-head]')!
    expect(head).toHaveTextContent('Background agents · 1')
    expect(head).toHaveTextContent('resumes when they finish')
    // The card that said the same is not drawn twice.
    expect(within(section).queryByText('Waiting on background work · 1 agent')).toBeNull()
  })

  // Owner, 2026-11-24 (translated): "it looks like work stopped and I don't
  // understand what's happening" — Now said Done while the lead waited on a
  // background agent and a release script.
  it('says what the turn waits on in the background, each with how long it has run', async () => {
    h.subagents = one()
    show(agent({
      live_subagents: 1,
      activity: { phrase: 'waiting on background work · 1 agent, 1 shell', at: iso(60_000), health: 'working', background: 1, background_tasks: 1 },
      background_work: [
        { kind: 'agent', id: 'a1', description: 'Map the store', started_at: now - 125_000 },
        { kind: 'shell', id: 'bja8lc5fk', description: 'Restart chain: merge #1045, release 0.192.0', command: '/tmp/rel0192b.sh', started_at: now - 2_820_000 },
      ],
    }))
    const section = await nowTree()
    expect(within(section).getByText('Waiting on background work · 1 agent, 1 shell')).toBeInTheDocument()
    expect(within(section).getByText('resumes when they finish')).toBeInTheDocument()
    expect(within(section).queryByText(/^Done$|Nothing running|Waiting for you/)).toBeNull()
    expect(screen.getByRole('status')).toHaveAccessibleName('Waiting on background work · 1 agent, 1 shell')
    // The command with how long it has run; the agent is in the tree under
    // it (Background agents · 1), not listed twice.
    const list = within(section).getByRole('list', { name: 'Background work' })
    const rows = within(list).getAllByRole('listitem')
    expect(rows).toHaveLength(1)
    expect(rows[0]).toHaveAttribute('data-kind', 'shell')
    expect(rows[0]).toHaveTextContent(/Background command: Restart chain: merge #1045, release 0\.192\.047m 00s/)
    expect(section.querySelector('[data-agents-head]')).toHaveTextContent('Background agents · 1')
  })

  it('lists a background agent the tree does not show, and a watch with no description by its command', async () => {
    h.subagents = { working: [], finished: 0 }
    show(agent({
      activity: { phrase: 'waiting on background work · 1 agent, 1 monitor', at: iso(60_000), health: 'working', background: 1, background_tasks: 1 },
      background_work: [
        { kind: 'agent', id: 'ad2f', description: 'Checks popover clipped at bottom', started_at: now - 600_000 },
        { kind: 'monitor', id: 'bvi3', command: 'tail -F rel.log', started_at: now - 30_000 },
      ],
    }))
    const section = await screen.findByRole('region', { name: 'Now' })
    expect(within(section).getByText('Waiting on background work · 1 agent, 1 monitor')).toBeInTheDocument()
    const rows = within(within(section).getByRole('list', { name: 'Background work' })).getAllByRole('listitem')
    expect(rows.map((r) => r.getAttribute('data-kind'))).toEqual(['agent', 'monitor'])
    expect(rows[0]).toHaveTextContent(/Checks popover clipped at bottom10m 00s/)
    expect(rows[1]).toHaveTextContent(/tail -F rel\.log30s/)
  })
})

// "Every section — the CI and Processes too" (owner, 2026-10-14, translated).
describe('folding every other section', () => {
  it('folds Now and Changes on their label to the line the label carries, and remembers it', async () => {
    const { unmount } = show(agent())
    const changes = () => document.querySelector('[data-fold="changes"]')!
    await within(screen.getByRole('region', { name: 'Changes' })).findByText('1 file')
    const label = within(screen.getByRole('region', { name: 'Changes' })).getByRole('button', { name: 'Changes' })
    expect(label).toHaveAttribute('aria-expanded', 'true')
    expect(changes()).not.toHaveAttribute('data-folded')
    fireEvent.click(label)
    expect(changes()).toHaveAttribute('data-folded')
    expect(changes().querySelector('[data-fold-only]')).toHaveTextContent('1 file +12 −3')
    const nowLabel = within(screen.getByRole('region', { name: 'Now' })).getByRole('button', { name: 'Now' })
    fireEvent.click(nowLabel)
    expect(document.querySelector('[data-fold="now"]')).toHaveAttribute('data-folded')
    expect(document.querySelector('[data-fold="now"] [data-fold-only]')).toHaveTextContent('Editing')
    expect(ownLayout('s1')?.looks).toMatchObject({ now: 'compact', changes: 'compact', ci: 'full', processes: 'full' })
    // The session's own: the global looks are as they were.
    expect(localStorage.getItem(LOOKS_KEY)).toBeNull()
    unmount()
    resetLooksForTest()
    resetPanelLayoutsForTest()
    show(agent())
    expect(changes()).toHaveAttribute('data-folded')
    fireEvent.click(within(screen.getByRole('region', { name: 'Changes' })).getByRole('button', { name: 'Changes' }))
    expect(changes()).not.toHaveAttribute('data-folded')
  })
})

// Owner, 2026-12-02 (translated): "For different sessions I may set up the
// right panel my own way … switched together with switching sessions. But it
// must be fast: not loading, shown at once as configured."
describe('a layout per session', () => {
  const view = (s: SessionSummary) => <Inspector session={s} sessionId={s.session_id} hasPermission={false} onClose={() => {}} onDetach={() => {}} summary={summary} />
  const two = () => agent({ session_id: 's2', stats: { ...agent().stats!, session_id: 's2' } })
  // The body in front: the others stay drawn, hidden (components/KeptViews).
  const folded = (id: string) => [...document.querySelectorAll(`[data-fold="${id}"]`)].find((el) => !el.closest('[style*="display: none"]'))!.hasAttribute('data-folded')
  const resetShown = () => [...document.querySelectorAll('[data-layout-reset]')].some((el) => !el.closest('[style*="display: none"]'))

  it('keeps a fold to the session it was made in, from the first render after a switch, and resets it', async () => {
    const { rerender } = await act(async () => render(view(agent())))
    expect(resetShown()).toBe(false)
    fireEvent.click(within(screen.getByRole('region', { name: 'Now' })).getByRole('button', { name: 'Now' }))
    expect(folded('now')).toBe(true)
    expect(screen.getByRole('button', { name: 'Reset to default layout' })).toBeInTheDocument()
    // Another session draws the global layout, and offers nothing to reset.
    rerender(view(two()))
    expect(folded('now')).toBe(false)
    expect(resetShown()).toBe(false)
    // Back, the fold is there on the first render, before any effect.
    rerender(view(agent()))
    expect(folded('now')).toBe(true)
    fireEvent.click(screen.getByRole('button', { name: 'Reset to default layout' }))
    expect(folded('now')).toBe(false)
    expect(ownLayout('s1')).toBeUndefined()
    expect(resetShown()).toBe(false)
  })

  it('makes a session’s layout the default for every session without its own', async () => {
    const { rerender } = await act(async () => render(view(agent())))
    fireEvent.click(within(screen.getByRole('region', { name: 'Now' })).getByRole('button', { name: 'Now' }))
    fireEvent.click(screen.getByRole('button', { name: 'Make default' }))
    expect(getLooks().now).toBe('compact')
    expect(ownLayout('s1')).toBeUndefined()
    rerender(view(two()))
    expect(folded('now')).toBe(true)
  })
})

// "I want to be able to reorder the sections, but so it doesn't trigger by
// accident — so everyone sets up what interests them" (owner, 2026-10-14,
// translated).
describe('arranging the cockpit', () => {
  const regions = () => ['Now', 'Context', 'Plan limits', 'Spend', 'Recent tool calls']
    .map((name) => screen.getByRole('region', { name }))
    .sort((a, b) => (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1))
    .map((r) => r.getAttribute('aria-label'))

  it('moves a section only in Arrange mode, keeps the order, and resets it', () => {
    const { unmount } = show(agent())
    expect(regions()).toEqual(['Now', 'Context', 'Plan limits', 'Spend', 'Recent tool calls'])
    expect(screen.queryByRole('button', { name: /Move .* up/ })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Arrange sections' }))
    const arrange = screen.getByRole('region', { name: 'Arrange sections' })
    // The sections give way to the list while arranging.
    expect(screen.queryByRole('region', { name: 'Spend' })).toBeNull()
    expect(within(arrange).getByRole('button', { name: 'Move Now up' })).toBeDisabled()
    expect(within(arrange).getByRole('button', { name: 'Reset to default order' })).toBeDisabled()
    within(arrange).getByRole('button', { name: 'Move Recent tools up' }).focus()
    for (let i = 0; i < 5; i++) fireEvent.click(within(arrange).getByRole('button', { name: 'Move Recent tools up' }))
    // The focus stays on the button pressed, so it can be pressed again.
    expect(document.activeElement).toHaveAccessibleName('Move Recent tools up')
    fireEvent.click(within(arrange).getByRole('button', { name: 'Move Spend up' }))
    expect(within(arrange).getAllByRole('listitem').map((li) => li.textContent?.replace(/[↑↓\d]/g, ''))).toEqual(
      ['Now', 'Recent tools', 'Context', 'Spend', 'Plan limits', 'Tasks', 'Connectors', 'Changes', 'CI', 'Release', 'Processes'])
    expect(ownLayout('s1')?.order).toEqual(['now', 'tools', 'context', 'spend', 'limits', 'tasks', 'connectors', 'changes', 'ci', 'release', 'processes'])
    // The session's own: the global order is as it was.
    expect(localStorage.getItem(ORDER_KEY)).toBeNull()
    fireEvent.click(within(arrange).getByRole('button', { name: 'Done' }))
    expect(regions()).toEqual(['Now', 'Recent tool calls', 'Context', 'Spend', 'Plan limits'])
    // A fresh page reads the order back.
    unmount()
    resetOrderForTest()
    resetPanelLayoutsForTest()
    show(agent())
    expect(regions()).toEqual(['Now', 'Recent tool calls', 'Context', 'Spend', 'Plan limits'])
    fireEvent.click(screen.getByRole('button', { name: 'Arrange sections' }))
    fireEvent.click(screen.getByRole('button', { name: 'Reset to default order' }))
    expect(localStorage.getItem(ORDER_KEY)).toBeNull()
    // Esc leaves, as Done does.
    fireEvent.keyDown(screen.getByRole('region', { name: 'Arrange sections' }), { code: 'Escape' })
    expect(screen.queryByRole('region', { name: 'Arrange sections' })).toBeNull()
    expect(regions()).toEqual(['Now', 'Context', 'Plan limits', 'Spend', 'Recent tool calls'])
  })

  it('reads a broken stored order as the default', () => {
    localStorage.setItem(ORDER_KEY, '{nope')
    show(agent())
    expect(regions()).toEqual(['Now', 'Context', 'Plan limits', 'Spend', 'Recent tool calls'])
  })
})

describe('compact context (ADR-085)', () => {
  const big = { tokens: 467_121, window: 1_000_000, pct: 46.7, next_call_usd: 0.2 }
  it('one click types /compact into a session Caprock started, then says the measured before and after', async () => {
    setLook('context', 'full')
    const { rerender } = show(agent({ context: big }))
    const ctx = screen.getByRole('region', { name: 'Context' })
    expect(within(ctx).getByText('~15% stays')).toBeInTheDocument()
    // What it is and where the figure comes from sit behind the ⓘ.
    expect(within(ctx).queryByText(/automatic compactions, 2026-09-29 – 2026-10-25/)).toBeNull()
    fireEvent.click(within(ctx).getByRole('button', { name: 'About compacting and its estimates' }))
    expect(within(ctx).getByText(/measured on one machine: 70 automatic compactions, 2026-09-29 – 2026-10-25/)).toBeInTheDocument()
    expect(within(ctx).getByText(/Claude Code records no usage for the summary call/)).toBeInTheDocument()
    fireEvent.click(within(ctx).getByRole('button', { name: /Compact context/ }))
    expect(await within(ctx).findByRole('button', { name: /Compacting…/ })).toBeDisabled()
    expect(h.compacted).toEqual(['s1'])
    // The boundary arrives, the next reply measures what stayed, and the
    // daemon's pass has made the estimate: one line, and the curve to the saving.
    const at = Date.now() + 500
    h.compaction = { session_id: 's1', running: false, queued: false, last: { at, trigger: 'manual', pre_tokens: 467_121, post_tokens: 61_388 },
      estimate: { at, warm: true, est_cost_usd: 0.0934, est_saved_usd: 13.5, turns_after: 3, pricing_version: 'p',
        series: [{ at, saved_usd: 0 }, { at: at + 1000, saved_usd: 4.5 }, { at: at + 2000, saved_usd: 13.5 }] } }
    rerender(<Inspector session={agent({ context: { tokens: 61_388, window: 1_000_000, pct: 6.1, next_call_usd: 0.03 } })} sessionId="s1" hasPermission={false} onClose={() => {}} onDetach={() => {}} summary={summary} />)
    expect(await within(ctx).findByText('now · 467k → 61k · cost ≈ $0.09')).toBeInTheDocument()
    expect(within(ctx).getByText('≈ $13.50')).toBeInTheDocument()
    expect(within(ctx).getByRole('img', { name: /Saved since the compaction, by time: ≈ \$13\.50 over 3 calls/ })).toBeInTheDocument()
    // Small again: the button is gone, the result stays.
    expect(within(ctx).queryByRole('button', { name: /Compact context/ })).toBeNull()
  })

  it('after a compaction the header and the line read the size it left, until a call measures it', async () => {
    setLook('context', 'full')
    const before = { tokens: 332_046, window: 1_000_000, pct: 33.2, next_call_usd: 0.1, at: now - 120_000 }
    h.compaction = { session_id: 's1', running: false, queued: false,
      last: { at: now - 60_000, trigger: 'manual', pre_tokens: 332_046, post_tokens: 20_541, duration_ms: 62_977 } }
    const { rerender } = show(agent({ context: before }))
    const ctx = screen.getByRole('region', { name: 'Context' })
    expect(await within(ctx).findByText(/was/)).toHaveTextContent('2% full · was 332k')
    expect(ctx).toHaveTextContent('20.5k / 1.00M')
    expect(within(ctx).getByRole('meter', { name: 'Context used' })).toHaveAttribute('aria-valuenow', '2')
    // The re-read price was the size before's: not shown against the size after.
    expect(ctx).not.toHaveTextContent('re-reads')
    // The next call measures it: its own figure, no "was".
    rerender(<Inspector session={agent({ context: { tokens: 31_000, window: 1_000_000, pct: 3.1, next_call_usd: 0.01, at: now - 1_000 } })} sessionId="s1" hasPermission={false} onClose={() => {}} onDetach={() => {}} summary={summary} />)
    await waitFor(() => expect(ctx).toHaveTextContent('31.0k / 1.00M'))
    expect(ctx).toHaveTextContent('3% full')
    expect(ctx).not.toHaveTextContent('was 332k')
  })

  it('while one runs: stripes on the meter, the time since it began and how long one usually takes', async () => {
    setLook('context', 'full')
    const typical = { count: 103, median_kept: 0.06, p90_kept: 0.2, median_pre: 300_000, median_post: 20_000, from: now - 86_400_000, to: now }
    h.compaction = { session_id: 's1', running: true, running_since: now - 16_000, queued: false, typical: { ...typical, median_duration_ms: 62_977 } }
    const { unmount } = show(agent({ context: { tokens: 332_046, window: 1_000_000, pct: 33.2, next_call_usd: 0.1, at: now - 30_000 } }))
    const ctx = screen.getByRole('region', { name: 'Context' })
    expect(await within(ctx).findByText('Compacting · 0:16 · usually ~1 min')).toBeInTheDocument()
    expect(within(ctx).getByRole('meter', { name: 'Context used' })).toHaveAttribute('data-compacting', 'true')
    expect(ctx).not.toHaveTextContent('% full')
    unmount()
    // No median from this machine (fewer than five timed): no "usually".
    h.compaction = { session_id: 's1', running: true, running_since: now - 16_000, queued: false, typical }
    show(agent({ context: { tokens: 332_046, window: 1_000_000, pct: 33.2, next_call_usd: 0.1, at: now - 30_000 } }))
    const again = screen.getByRole('region', { name: 'Context' })
    expect(await within(again).findByText('Compacting · 0:16')).toBeInTheDocument()
    expect(again).not.toHaveTextContent('usually')
  })

  it('a compaction started in the terminal shows as soon as the session narrates it', async () => {
    setLook('context', 'full')
    const big = { tokens: 332_046, window: 1_000_000, pct: 33.2, next_call_usd: 0.1, at: now - 30_000 }
    const { rerender } = show(agent({ context: big }))
    const ctx = screen.getByRole('region', { name: 'Context' })
    await within(ctx).findByText(/33%/)
    h.compaction = { session_id: 's1', running: true, running_since: now - 3_000, queued: false }
    rerender(<Inspector session={agent({ context: big, activity: { phrase: 'compacting context', at: iso(3_000), health: 'working' } })} sessionId="s1" hasPermission={false} onClose={() => {}} onDetach={() => {}} summary={summary} />)
    expect(await within(ctx).findByText('Compacting · 0:03')).toBeInTheDocument()
  })

  it('the collapsed line carries the icon from 60% full', () => {
    show(agent())
    const ctx = screen.getByRole('region', { name: 'Context' })
    expect(ctx).toHaveAttribute('data-look', 'compact')
    fireEvent.click(within(ctx).getByRole('button', { name: 'Compact context' }))
    expect(h.compacted).toEqual(['s1'])
  })

  it('not under 60% on the collapsed line, nor under 100k tokens anywhere', () => {
    const { unmount } = show(agent({ context: big }))
    expect(within(screen.getByRole('region', { name: 'Context' })).queryByRole('button', { name: 'Compact context' })).toBeNull()
    unmount()
    setLook('context', 'full')
    show(agent({ context: { tokens: 80_000, window: 100_000, pct: 80, next_call_usd: 0 } }))
    expect(within(screen.getByRole('region', { name: 'Context' })).queryByRole('button', { name: /Compact context/ })).toBeNull()
  })

  it('never types into a terminal Caprock did not start: the command to type there instead', () => {
    setLook('context', 'full')
    show(agent({ owned: false, context: big }))
    const ctx = screen.getByRole('region', { name: 'Context' })
    expect(within(ctx).queryByRole('button', { name: /Compact context/ })).toBeNull()
    expect(within(ctx).getByRole('button', { name: '/compact' })).toBeInTheDocument()
    expect(within(ctx).getByText(/Caprock does not type into a terminal it did not start/)).toBeInTheDocument()
    expect(h.compacted).toEqual([])
  })
})

// A model with no price in the pricing table (Claude Code on Kimi, after a
// limit moved it there) left the panel saying $0.00 — that the work was
// free. Rule 6: the cost is unknown, or partial when some turns were priced.
describe('turns with no price', () => {
  const unpriced: Event[] = [
    { id: 11, ts: iso(30_000), session_id: 's1', source: 'transcript', kind: 'turn.assistant', model: 'kimi-k3', payload: {}, tokens: { in: 10, out: 20, cache_read: 0, cache_write: 0 } },
    { id: 12, ts: iso(10_000), session_id: 's1', source: 'transcript', kind: 'turn.assistant', model: 'kimi-k3', payload: {}, tokens: { in: 30, out: 5, cache_read: 0, cache_write: 0 } },
  ]
  const kimi = (p: Partial<SessionSummary['stats']> = {}) => agent({
    model: 'kimi-k3', model_display: undefined,
    stats: { session_id: 's1', turns: 2, tool_calls: 0, files_touched: 0, tokens_in: 40, tokens_out: 25, cache_read: 0, cache_write: 0, cost_usd: 0, unpriced_turns: 2, ...p },
  })

  it('says the cost is unknown, never $0.00, in the figures and the Spend section', async () => {
    h.events = unpriced
    show(kimi())
    const line = screen.getByRole('button', { name: /^Cost —\. Choose what this line shows/ })
    expect(line).toHaveAttribute('title', expect.stringContaining('No price for kimi-k3'))
    const region = screen.getByRole('region', { name: 'Spend' })
    await waitFor(() => expect(region.querySelector('[data-spend-total]')).toHaveTextContent('—'))
    expect(region.querySelector('[data-spend-total]')).toHaveAttribute('data-cost-state', 'unknown')
    expect(region).toHaveTextContent('No price for kimi-k3: the cost is unknown, not $0.00.')
    expect(document.querySelector('[data-hero-line="cost"]')).not.toHaveTextContent('$')
    // The headline too, when it is the cost.
    fireEvent.click(screen.getByRole('button', { name: /Headline: Burn rate/ }))
    fireEvent.click(within(screen.getByRole('menu', { name: 'Headline figure' })).getByRole('menuitemradio', { name: /Cost/ }))
    expect(screen.getByLabelText('Cost —')).toHaveAttribute('title', expect.stringContaining('No price for kimi-k3'))
  })

  it('marks a cost that left unpriced turns out as partial', async () => {
    h.events = [...events, ...unpriced]
    show(kimi({ cost_usd: 1.84, unpriced_turns: 2 }))
    const line = screen.getByRole('button', { name: /^Cost \$1\.84\+\. Choose what this line shows/ })
    // The unpriced turns' model is named once the cockpit holds them.
    await waitFor(() => expect(line).toHaveAttribute('title', expect.stringContaining('Partial: $1.84 is what could be priced; 2 turns on kimi-k3')))
    const region = screen.getByRole('region', { name: 'Spend' })
    await waitFor(() => expect(region.querySelector('[data-spend-total]')).toHaveTextContent('$1.84+'))
    expect(region.querySelector('[data-spend-total]')).toHaveAttribute('data-cost-state', 'partial')
  })
})

// A cursor-agent chat Caprock started (2026-11-23 report): Cursor's hooks
// carry no tokens and no cost, and the hero read "0 tok · $0.00 cost" with a
// blank burn rate — "free, nothing used", an invented figure. Every figure
// the agent does not record is a dash with its sentence (SessionSummary.gaps).
describe('a cursor-agent chat', () => {
  const TOK = "Cursor CLI doesn't save token counts on this computer"
  const COST = "Cursor CLI doesn't save what a chat costs on this computer"
  const hooked: Event[] = [
    { id: 21, ts: iso(30_000), session_id: 's1', source: 'hook', kind: 'turn.assistant', model: 'composer-2.5', payload: {}, cost_usd: 0 },
    { id: 22, ts: iso(10_000), session_id: 's1', source: 'hook', kind: 'turn.assistant', model: 'composer-2.5', payload: {}, cost_usd: 0 },
  ]
  const cli = () => agent({
    agent: 'cursor', model: 'composer-2.5', model_display: undefined, started_at: now - 600_000,
    stats: { session_id: 's1', turns: 2, tool_calls: 3, files_touched: 1, tokens_in: 0, tokens_out: 0, cache_read: 0, cache_write: 0, cost_usd: 0 },
    savings: undefined, context: undefined,
    gaps: { tokens: TOK, cost: COST, cache: "Cursor doesn't save cache reads or writes on this computer" },
  })

  it('shows a dash with the sentence for tokens, cost and burn, never 0 or $0.00', async () => {
    h.events = hooked
    show(cli())
    // The headline, burn rate by default.
    const head = document.querySelector('[data-headline]')!
    expect(head).toHaveAttribute('data-headline', 'burn')
    const num = head.querySelector('.cockpit-hero-num')!
    expect(num).toHaveTextContent('—')
    expect(num).toHaveAttribute('title', COST)
    // The two lines under it: tokens and cost.
    const tok = screen.getByRole('button', { name: /^Tokens —\. Choose what this line shows/ })
    expect(tok).toHaveAttribute('title', TOK)
    const cost = screen.getByRole('button', { name: /^Cost —\. Choose what this line shows/ })
    expect(cost).toHaveAttribute('title', COST)
    expect(document.querySelector('[data-hero-line="cost"]')).not.toHaveTextContent('$')
    expect(document.querySelector('[data-hero-line="tokens"]')).not.toHaveTextContent('0')
    // The menu offers the same dashes.
    fireEvent.click(screen.getByRole('button', { name: /Headline: Burn rate/ }))
    const menu = screen.getByRole('menu', { name: 'Headline figure' })
    for (const name of [/^Cost/, /^Tokens/, /^Burn rate/, /^Cache hit rate/, /^Last call/]) {
      expect(within(menu).getByRole('menuitemradio', { name })).toHaveTextContent('—')
    }
    expect(menu).not.toHaveTextContent('$0.00')
    // The Spend chart says why, in the agent's sentence.
    const region = screen.getByRole('region', { name: 'Spend' })
    await waitFor(() => expect(region).toHaveTextContent(`${COST}.`))
    expect(region.querySelector('[data-spend-total]')).toHaveTextContent('—')
    expect(region).not.toHaveTextContent('$0.00')
  })

  // The reason was a hover title alone, and a dash read as Caprock broken
  // (owner, 2026-11-23): every dash the agent leaves has a mark beside it.
  it('puts an info mark after every dash the agent leaves', async () => {
    h.events = hooked
    show(cli())
    const said = (why: string) => `${why}, so there is nothing for Caprock to show.`
    // The headline (burn, a cost gap) and the two lines under it.
    const head = document.querySelector('[data-headline]')!
    expect(within(head as HTMLElement).getByRole('button', { name: said(COST) })).toHaveAttribute('data-gap-mark')
    const lines = Array.from(document.querySelectorAll('[data-hero-line]')).map((b) => b.parentElement!)
    expect(lines.map((l) => l.querySelector('[data-gap-mark]')?.getAttribute('aria-label'))).toEqual([said(TOK), said(COST)])
    // Hovering it says why.
    fireEvent.pointerOver(within(head as HTMLElement).getByRole('button', { name: said(COST) }), { pointerType: 'mouse' })
    expect(screen.getByRole('tooltip')).toHaveTextContent(said(COST))
    // In a menu the item is the control: the glyph alone, the sentence its title.
    fireEvent.click(screen.getByRole('button', { name: /Headline: Burn rate/ }))
    const item = within(screen.getByRole('menu', { name: 'Headline figure' })).getByRole('menuitemradio', { name: /^Tokens/ })
    expect(item.querySelector('[data-gap-mark="decorative"]')).not.toBeNull()
    expect(within(item).queryByRole('button')).toBeNull()
    // The chart's total.
    const region = screen.getByRole('region', { name: 'Spend' })
    await waitFor(() => expect(region.querySelector('[data-spend-total] [data-gap-mark]')).toHaveAttribute('aria-label', said(COST)))
  })

  it('says so in the Numbers row too', () => {
    h.events = hooked
    show(cli())
    showNumbers()
    const region = screen.getByRole('region', { name: 'Spend' })
    expect(region).not.toHaveTextContent('$0.00')
    expect(region).not.toHaveTextContent(/\b0 tok/)
    // Each dash in it has its mark; a figure the agent keeps has none.
    for (const dd of Array.from(region.querySelectorAll('[data-spend-numbers] dd'))) {
      expect(!!dd.querySelector('[data-gap-mark]')).toBe(dd.textContent!.startsWith('—'))
    }
    expect(region.querySelectorAll('[data-spend-numbers] dd [data-gap-mark]').length).toBeGreaterThan(0)
  })

  it('keeps an editor chat with a cost from Cursor priced', () => {
    show(agent({ agent: 'cursor', gaps: { cache: "Cursor doesn't save cache reads or writes on this computer" } }))
    expect(screen.getByRole('button', { name: /^Cost \$1\.84\. Choose what this line shows/ })).toBeInTheDocument()
    expect(document.querySelector('[data-gap-mark]')).toBeNull()
  })
})
