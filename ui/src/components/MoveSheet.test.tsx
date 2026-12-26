import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MoveHost, MoveMenuItem, MovedTo } from './MoveSheet'
import { closeMove, goesAlong, moveLabel, moveNotes, openMove, stepText, type MoveCheck, type MoveResult } from '@/lib/moveSession'
import type { Machine } from '@/lib/machines'

const m5: Machine = { id: 'm5', name: 'M5', relay: '', added_at: 1, status: 'online', role: 'controller', kind: 'machine', streams: 0 }
const box: Machine = { ...m5, id: 'box', name: 'agent015' }
const check: MoveCheck = { from: 'M1', to: 'M5', branch: 'feat/x', unpushed: 2, changed: 1, new: 3, live: true, owned: true, repo: '/code/app' }
const moved: MoveResult = { session_id: 's2', cwd: '/w', branch: 'feat/x', machine: 'm5', name: 'M5', stopped: true }

let machines: Machine[]
let checks: MoveCheck[]
let lines: unknown[]
let asked: { path: string; body: Record<string, unknown> }[]

beforeEach(() => {
  machines = [m5]
  checks = [check]
  lines = [{ step: 'reading' }, { step: 'sending', sent: 5, total: 10 }, { step: 'starting' }, { moved }]
  asked = []
  vi.stubGlobal('fetch', vi.fn(async (url: string, init?: RequestInit) => {
    const json = (v: unknown) => new Response(JSON.stringify(v), { status: 200, headers: { 'Content-Type': 'application/json' } })
    if (String(url).startsWith('/v1/machines')) return json({ machines })
    asked.push({ path: String(url), body: JSON.parse(String(init?.body)) as Record<string, unknown> })
    if (url === '/v1/moves/check') return json(checks.length > 1 ? checks.shift() : checks[0])
    if (url === '/v1/moves') return new Response(lines.map((l) => JSON.stringify(l)).join('\n') + '\n', { status: 200 })
    return json({})
  }))
})
afterEach(() => { cleanup(); closeMove(); vi.unstubAllGlobals(); vi.useRealTimers() })

const sheet = (from = '') => {
  const onMoved = vi.fn()
  render(<MoveHost onMoved={onMoved} />)
  openMove({ session: 's1', from, title: 'Fix the build' })
  return onMoved
}

/** Move, once both computers have been looked at. */
const press = async () => {
  const b = await screen.findByRole('button', { name: 'Move' })
  await waitFor(() => expect((b as HTMLButtonElement).disabled).toBe(false))
  fireEvent.click(b)
}

describe('the move sheet', () => {
  it('says what goes and what stays, then moves it and opens it there', async () => {
    const onMoved = sheet()
    await screen.findByText('Branch feat/x, with 2 commits not pushed anywhere')
    screen.getByText('What is not committed yet: 1 changed file and 3 new files')
    screen.getByText(/Files git ignores: \.env/)
    screen.getByText(/It ends once the session runs on M5/)
    expect(asked.map((a) => a.path)).toEqual(['/v1/moves/check'])
    fireEvent.click(screen.getByRole('button', { name: 'Move' }))
    await waitFor(() => expect(onMoved).toHaveBeenCalledWith(moved, 'Fix the build'))
    expect(asked.at(-1)).toEqual({ path: '/v1/moves', body: { session: 's1', from: '', to: 'm5' } })
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })

  it('cannot be pressed while the session is in a turn, and looks again', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    checks = [{ ...check, refusal: 'It is in the middle of a turn', state: 'wait' }, check]
    sheet()
    await screen.findByText(/in the middle of a turn/)
    expect(screen.queryByRole('button', { name: 'Move' })).toBeNull()
    await vi.advanceTimersByTimeAsync(5000)
    await screen.findByRole('button', { name: 'Move' })
  })

  it('offers to clone a repository that is not there', async () => {
    checks = [{ ...check, repo: undefined, state: 'missing', clone_url: 'git@github.com:o/app.git' }]
    sheet()
    fireEvent.click(await screen.findByRole('button', { name: 'Clone and move' }))
    await waitFor(() => expect(asked.at(-1)?.body).toEqual({ session: 's1', from: '', to: 'm5', clone: true }))
  })

  it('shows why it stopped, and stays', async () => {
    lines = [{ step: 'reading' }, { error: 'It did not start on M5: no', state: 'error' }]
    const onMoved = sheet()
    await press()
    await screen.findByText('It did not start on M5: no')
    expect(onMoved).not.toHaveBeenCalled()
  })

  it('says what did not go as asked before it closes', async () => {
    lines = [{ moved: { ...moved, branch: 'caprock/moved-feat-x', renamed: 'in use', stopped: false, left_running: true, used_meanwhile: true } }]
    const onMoved = sheet()
    await press()
    await screen.findByText(/works on caprock\/moved-feat-x/)
    screen.getByText(/was used while it moved, so it was left running/)
    expect(onMoved).toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Done' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })

  it('can be closed while it starts there, and still opens it', async () => {
    let end!: () => void
    const enc = new TextEncoder()
    const last = new Promise<void>((r) => { end = r }).then(() => ({ done: false, value: enc.encode(JSON.stringify({ moved }) + '\n') }))
    const reads = [Promise.resolve({ done: false, value: enc.encode(JSON.stringify({ step: 'starting' }) + '\n') }), last]
    const base = globalThis.fetch
    vi.stubGlobal('fetch', vi.fn((url: string, init?: RequestInit) => url !== '/v1/moves' ? base(url, init) : Promise.resolve({
      ok: true, body: { getReader: () => ({ read: () => reads.shift() ?? Promise.resolve({ done: true }) }) },
    })))
    const onMoved = sheet()
    await press()
    await screen.findByText(/^Starting it on M5/)
    fireEvent.click(screen.getByText('Close', { selector: 'button' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    end()
    await waitFor(() => expect(onMoved).toHaveBeenCalled())
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('brings one here from another computer, or on to a third', async () => {
    machines = [m5, box]
    sheet('m5')
    const here = await screen.findByRole('radio', { name: 'This computer' })
    expect((here as HTMLInputElement).checked).toBe(true)
    expect(screen.queryByRole('radio', { name: 'M5' })).toBeNull()
    fireEvent.click(screen.getByRole('radio', { name: 'agent015' }))
    await waitFor(() => expect(asked.at(-1)?.body).toEqual({ session: 's1', from: 'm5', to: 'box' }))
  })
})

describe('the menu item', () => {
  const s = { session_id: 's1', agent: 'claude' as const, cwd: '/w' }
  it('names the one computer, and is absent with none or for another agent', async () => {
    const { rerender } = render(<MoveMenuItem session={s} title="" onPick={() => {}} />)
    await screen.findByText('Continue on M5…')
    rerender(<MoveMenuItem session={{ ...s, agent: 'codex' }} title="" onPick={() => {}} />)
    expect(screen.queryByText(/Continue on/)).toBeNull()
    expect(moveLabel([], '')).toBe('')
    expect(moveLabel([m5, box], '')).toBe('Continue on another computer…')
    expect(moveLabel([m5], 'm5')).toBe('Continue on this computer…')
  })
})

it('an ended session says where it went on', () => {
  render(<MovedTo s={{ status: 'ended', moved_to: { machine: 'm5', name: 'M5', session_id: 's2', at: 1 } }} />)
  screen.getByText(/This conversation continues on M5/)
  expect(screen.getByRole('link').getAttribute('href')).toBe('#/m/m5/session/s2')
})

it('words what goes, the steps and the notes', () => {
  expect(goesAlong({ ...check, branch: '', unpushed: 0, changed: 0, new: 0 })).toEqual(['The conversation, with its full history', 'The commit it is on'])
  expect(stepText({ step: 'sending', sent: 1, total: 3 }, 'M5')).toBe('Sending: 33%')
  expect(moveNotes(moved, 'M1')).toEqual([])
})
