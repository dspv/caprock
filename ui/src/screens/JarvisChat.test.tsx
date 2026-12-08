import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { JarvisMessage, JarvisThreadView } from '@/lib/api'

const h = vi.hoisted(() => ({
  queue: [] as [string, string][],
  spawns: [] as unknown[],
  answers: [] as [string, string, string][],
  options: [] as [string, unknown][],
  acted: [] as [number, string, string | undefined][],
  notNow: [] as number[],
  said: [] as unknown[],
  signals: [] as [string, string][],
  permission: { id: 'p-1', tool: 'Bash', detail: 'git push', since: '' } as unknown,
}))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api,
    jarvis: async () => ({ generated_at: 0, headline: {}, needs_you: [], projects: [{ name: 'web', live: 1, waiting: 0 }],
      agents: [{ session_id: 'w1', project: 'web', dir: '/w/web', agent: 'claude', title: 'Login fix', state: 'idle', now: 'Done', plan: null, cost_today_usd: 0, started_at: 0, last_activity_at: 1, controllable: true }] }),
    queueSend: async (id: string, text: string) => { h.queue.push([id, text]); return { sent: false, queued: true } },
    spawn: async (req: unknown) => { h.spawns.push(req); return { session_id: 'new1' } },
    permission: async () => ({ permission: h.permission }),
    answerPermission: async (id: string, pid: string, choice: string) => { h.answers.push([id, pid, choice]) },
    answerQuestion: async (id: string, a: unknown) => { h.options.push([id, a]) },
    signal: async (id: string, action: string) => { h.signals.push([id, action]) },
    jarvisActed: async (id: number, action: string, label?: string) => { h.acted.push([id, action, label]); return { id } },
    jarvisNotNow: async (id: number) => { h.notNow.push(id); return { id, snooze_until: 0 } },
    jarvisSay: async (body: unknown) => { h.said.push(body); return { messages: [] } },
    agentCatalog: async () => ({ agents: [] }),
    settings: async () => ({}),
    status: async () => ({ claude_available: true }),
  } }
})
vi.mock('@/lib/projects', async (orig) => {
  const actual = await orig<typeof import('@/lib/projects')>()
  return { ...actual, projectsApi: { ...actual.projectsApi, list: async () => [{ id: 'p1', name: 'web', root: '/w/web', kind: 'folder' }] } }
})

import { JarvisThread } from './JarvisChat'

afterEach(() => {
  h.queue = []; h.spawns = []; h.answers = []; h.options = []; h.acted = []; h.notNow = []; h.said = []; h.signals = []
})

const NOW = new Date(2026, 11, 8, 10, 0).getTime()
const STRINGS = { title: 'Jarvis', subtitle: 'Writes when something needs you or is done', placeholder: 'Message: @project what to do', send: 'Send', overview: 'Overview', empty: 'Nothing yet.', today: 'Today', yesterday: 'Yesterday', watch_only: 'Watch only' }

function msg(p: Partial<JarvisMessage> & Pick<JarvisMessage, 'id' | 'kind'>): JarvisMessage {
  return { at: NOW - 60_000, updated_at: NOW - 60_000, role: 'jarvis', text: '', ...p }
}

const thread = (messages: JarvisMessage[]): JarvisThreadView => ({ messages, voice: { lang: 'en', formal: false, gender: 'n' }, strings: STRINGS })

const brief = msg({ id: 1, kind: 'brief', at: NOW - 3 * 3600_000, text: 'Good morning. Here is where things stand.', lines: [
  { kind: 'finished', label: 'Overnight', text: '2 sessions finished.', sources: [{ label: 'Login fix (web)', session_id: 'w1' }, { label: 'Docs (api)', session_id: 'a1' }] },
  { kind: 'broke', label: 'Broke', text: 'CI is red on main in api.', actions: [{ id: 'hand_off', label: 'Hand to agent', primary: true }],
    need: { kind: 'ci', project: 'api', branch: 'main', workflow: 'CI', job: 'test', url: 'https://github.com/o/api/actions/runs/1', controllable: true, dir: '/w/api' } },
  { kind: 'spend', label: 'Spend', text: '$12.40 yesterday, at API list price.', sources: [{ label: 'Cost', route: 'cost' }] },
] })
const permission = msg({ id: 2, kind: 'need', status: 'open', label: 'Permission', text: 'web wants to run a command.', detail: 'git push origin feat/x', detail_code: true,
  need: { kind: 'permission', session_id: 'w1', project: 'web', controllable: true },
  actions: [{ id: 'allow', label: 'Allow', primary: true }, { id: 'deny', label: 'Deny' }, { id: 'not_now', label: 'Not now' }],
  sources: [{ label: 'Login fix (web)', session_id: 'w1' }] })
const question = msg({ id: 3, kind: 'need', status: 'open', label: 'Question', text: 'api asks:', detail: 'Which database?',
  need: { kind: 'question', reason: 'dialog', session_id: 'a1', project: 'api', controllable: true },
  actions: [{ id: 'option', label: 'Postgres', option: 1, star: true, primary: true }, { id: 'option', label: 'SQLite', option: 0 }, { id: 'not_now', label: 'Not now' }],
  reply: true, reply_hint: 'Or write your own answer' })
const resolved = msg({ id: 4, kind: 'need', status: 'resolved', label: 'Permission', text: 'docs wants to edit README.md.', note: 'Answered in the terminal.',
  need: { kind: 'permission', session_id: 'd1', project: 'docs', controllable: true } })
const said = msg({ id: 5, kind: 'said', role: 'user', text: '@web fix the login test' })

const bubble = (id: number) => document.querySelector(`[data-jarvis-msg][data-id="${id}"]`) as HTMLElement

describe('JarvisThread', () => {
  it('draws Jarvis on the left and the person on the right, with a day line, buttons inside the bubbles and sources as links', () => {
    render(<JarvisThread view={thread([brief, permission, question, resolved, said])} now={NOW} onOpenSession={vi.fn()} />)
    expect(screen.getByText('Today')).toBeInTheDocument()
    expect(bubble(1)).toHaveTextContent('Good morning')
    expect([...bubble(1).querySelectorAll('[data-jarvis-line]')].map((l) => l.getAttribute('data-jarvis-line'))).toEqual(['finished', 'broke', 'spend'])
    expect(within(bubble(1)).getByRole('button', { name: 'Login fix (web)' })).toBeInTheDocument()
    expect(within(bubble(1)).getByRole('link', { name: 'Cost' })).toHaveAttribute('href', '#/cost')
    // A permission: its buttons inside the bubble, the command as code.
    expect(within(bubble(2)).getByText('git push origin feat/x').tagName).toBe('PRE')
    expect([...bubble(2).querySelectorAll('[data-jarvis-action]')].map((b) => b.getAttribute('data-jarvis-action'))).toEqual(['allow', 'deny', 'not_now'])
    // The recommended option first, starred.
    const first = bubble(3).querySelector('[data-jarvis-action="option"]')!
    expect(first).toHaveTextContent('Postgres')
    expect(first).toHaveAttribute('data-star', 'true')
    // Resolved: its note, no buttons.
    expect(bubble(4)).toHaveAttribute('data-status', 'resolved')
    expect(bubble(4)).toHaveTextContent('Answered in the terminal.')
    expect(bubble(4).querySelectorAll('[data-jarvis-action]')).toHaveLength(0)
    // The person's message on the right.
    expect(bubble(5).className).toContain('justify-end')
    expect(screen.getByRole('link', { name: 'Overview' })).toHaveAttribute('href', '#/jarvis/overview')
  })

  it('Allow answers the waiting prompt by its id and records what was pressed', async () => {
    const changed = vi.fn()
    render(<JarvisThread view={thread([permission])} now={NOW} onOpenSession={vi.fn()} onChanged={changed} />)
    fireEvent.click(within(bubble(2)).getByRole('button', { name: 'Allow' }))
    await waitFor(() => expect(h.acted).toEqual([[2, 'allow', undefined]]))
    expect(h.answers).toEqual([['w1', 'p-1', 'allow']])
    expect(changed).toHaveBeenCalled()
  })

  it('an option answers the dialog by its index; Not now snoozes the message', async () => {
    render(<JarvisThread view={thread([question])} now={NOW} onOpenSession={vi.fn()} />)
    fireEvent.click(within(bubble(3)).getByRole('button', { name: /Postgres/ }))
    await waitFor(() => expect(h.options).toEqual([['a1', { option: 1 }]]))
    await waitFor(() => expect(h.acted).toEqual([[3, 'option', 'Postgres']]))
    fireEvent.click(within(bubble(3)).getByRole('button', { name: 'Not now' }))
    await waitFor(() => expect(h.notNow).toEqual([3]))
  })

  it('a reply to a dialog goes on its Other row', async () => {
    render(<JarvisThread view={thread([question])} now={NOW} onOpenSession={vi.fn()} />)
    fireEvent.change(within(bubble(3)).getByLabelText('Or write your own answer'), { target: { value: 'DuckDB' } })
    fireEvent.click(within(bubble(3)).getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(h.options).toEqual([['a1', { text: 'DuckDB' }]]))
  })

  it('@project text goes to the project agent Caprock started, and the thread is told', async () => {
    render(<JarvisThread view={thread([])} now={NOW} onOpenSession={vi.fn()} />)
    const box = screen.getByLabelText('Message: @project what to do')
    fireEvent.change(box, { target: { value: '@web fix the login test' } })
    fireEvent.keyDown(box, { key: 'Enter' })
    await waitFor(() => expect(h.said).toHaveLength(1))
    expect(h.said[0]).toMatchObject({ text: '@web fix the login test', outcome: 'queued', project: 'web', session_id: 'w1' })
    expect(h.queue).toEqual([['w1', 'fix the login test']])
  })

  it('plain text is said to Jarvis as it is, routed nowhere', async () => {
    render(<JarvisThread view={thread([])} now={NOW} onOpenSession={vi.fn()} />)
    const box = screen.getByLabelText('Message: @project what to do')
    fireEvent.change(box, { target: { value: 'how is it going?' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(h.said).toEqual([{ text: 'how is it going?' }]))
    expect(h.queue).toEqual([])
    expect(h.spawns).toEqual([])
  })

  it('Hand to agent sends the red CI to the project, starting a session where none is live', async () => {
    render(<JarvisThread view={thread([brief])} now={NOW} onOpenSession={vi.fn()} />)
    fireEvent.click(within(bubble(1)).getByRole('button', { name: 'Hand to agent' }))
    await waitFor(() => expect(h.spawns).toHaveLength(1))
    expect(h.spawns[0]).toMatchObject({ cwd: '/w/api', prompt: 'Fix the red CI on main: CI / test. https://github.com/o/api/actions/runs/1' })
    await waitFor(() => expect(h.said[0]).toMatchObject({ outcome: 'started', project: 'api', session_id: 'new1' }))
  })

  it('an empty thread says what will appear', () => {
    render(<JarvisThread view={thread([])} now={NOW} onOpenSession={vi.fn()} />)
    expect(document.querySelector('[data-jarvis-empty]')).toHaveTextContent('Nothing yet.')
  })
})
