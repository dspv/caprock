import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { AddWithKey, JoinWithKey, planOf } from './JoinKey'
import { JoinSetup, joinSetupLine } from './JoinSetup'
import { joinApi, repoLines, windowsJoinLine, type JoinStep } from '@/lib/machines'

const KEY = 'cj1-AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyAhIiMkJSYnKCkqKywtLi8wMTIzNDU2Nzg5Ojs8PT4_QEFCQ0RFRkdISUpLTE1OT1BR'
const waiting = { state: 'waiting' as const, expires_at: Date.now() + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online', key: KEY }

describe('a key that sets the new computer up (ADR-108, 2026-12-10)', () => {
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
  })

  it('starts with every tool and the sign-ins ticked, never the bypass warning', async () => {
    const make = vi.spyOn(joinApi, 'make').mockResolvedValue({ ...waiting, setup: true })
    render(<AddWithKey />)
    const bypass = document.querySelector<HTMLInputElement>('[data-join-bypass]')!
    expect(bypass.checked).toBe(false)
    for (const t of ['git', 'node', 'gh', 'python']) {
      expect(document.querySelector<HTMLInputElement>(`[data-join-tool="${t}"]`)!.checked).toBe(true)
    }
    fireEvent.click(screen.getByRole('button', { name: 'Add with a key' }))
    await screen.findByText(`$ caprock join ${KEY}`)
    expect(make).toHaveBeenCalledWith({ tools: ['git', 'node', 'gh', 'python'], sign_ins: true })
    // The one PowerShell line for a Windows PC, and what happens once it joins.
    expect(document.querySelector('[data-join-windows]')!.textContent).toContain(windowsJoinLine(KEY))
    expect(document.querySelector('[data-join-key-safe]')!.textContent).toContain('sets it up as you ticked')
  })

  it('sends the bypass acceptance only when "I accept" is ticked, and the repositories typed', async () => {
    const make = vi.spyOn(joinApi, 'make').mockResolvedValue({ ...waiting, setup: true })
    render(<AddWithKey />)
    fireEvent.click(document.querySelector('[data-join-tool="python"]')!)
    fireEvent.click(document.querySelector('[data-join-signins]')!)
    fireEvent.click(document.querySelector('[data-join-bypass]')!)
    fireEvent.change(document.querySelector('[data-join-repos]')!, { target: { value: 'https://github.com/o/a\n\n git@github.com:o/b.git ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add with a key' }))
    await screen.findByText(`$ caprock join ${KEY}`)
    expect(make).toHaveBeenCalledWith({ tools: ['git', 'node', 'gh'], accept_bypass: true, repos: ['https://github.com/o/a', 'git@github.com:o/b.git'] })
  })

  it('words a plan', () => {
    expect(planOf([], false, false, '  ')).toEqual({})
    expect(planOf(['python', 'git'], true, false, '')).toEqual({ tools: ['git', 'python'], sign_ins: true })
    expect(repoLines('a, b\nc')).toEqual(['a', 'b', 'c'])
  })

  it('says nothing about running before its first read answers, so a just-joined page stays paused', async () => {
    let answer: (v: { steps: JoinStep[]; done: boolean } | null) => void = () => {}
    vi.spyOn(joinApi, 'setup').mockReturnValue(new Promise((r) => { answer = r }))
    const running = vi.fn()
    render(<JoinSetup id="pc" name="Win PC" onRunning={running} />)
    await new Promise((r) => setTimeout(r, 20))
    expect(running).not.toHaveBeenCalled()
    answer(null)
    await vi.waitFor(() => expect(running).toHaveBeenCalledWith(false))
  })

  it('shows each step as the daemon drives it, and says when it is over', async () => {
    const steps: JoinStep[] = [
      { id: 'tool:git', kind: 'tool', label: 'Git', state: 'ok', detail: 'Installed.' },
      { id: 'tool:node', kind: 'tool', label: 'Node.js', state: 'running' },
      { id: 'repo:1', kind: 'repo', label: 'Clone app', state: 'pending' },
    ]
    vi.spyOn(joinApi, 'setup').mockResolvedValue({ steps, done: false })
    const running = vi.fn()
    render(<JoinSetup id="pc" name="Win PC" onRunning={running} />)
    const region = await screen.findByRole('region', { name: 'Setting up Win PC' })
    expect(region.querySelector('[data-join-setup-line]')!.textContent).toBe('1 of 3 done · Node.js…')
    expect(region.querySelector('[data-join-step="tool:node"]')!.getAttribute('data-state')).toBe('running')
    await vi.waitFor(() => expect(running).toHaveBeenLastCalledWith(true))
    expect(joinSetupLine([{ ...steps[0]! }, { ...steps[1]!, state: 'failed' }], true)).toBe('Set up from the key: 1 of 2 need you.')
    expect(joinSetupLine([{ ...steps[0]! }], true)).toBe('Set up from the key: all 1 done.')
  })

  it('shows nothing for a computer that joined without a plan', async () => {
    const setup = vi.spyOn(joinApi, 'setup').mockResolvedValue(null)
    const { container } = render(<JoinSetup id="pc" name="Win PC" />)
    await vi.waitFor(() => expect(setup).toHaveBeenCalled())
    expect(container.textContent).toBe('')
  })

  it('on the new computer, says the other one now sets it up', async () => {
    vi.spyOn(joinApi, 'join').mockResolvedValue({ controller: 'x', controller_name: 'MacBook', status: 'online', name: 'Home PC', turned_on_remote: false, relay: '',
      steps: [{ id: 'tool:git', kind: 'tool', label: 'Git', state: 'pending' }] })
    render(<JoinWithKey onJoined={() => {}} />)
    fireEvent.change(screen.getByLabelText(/Join with a key/), { target: { value: KEY } })
    fireEvent.click(screen.getByRole('button', { name: 'Join' }))
    const done = await screen.findByRole('status')
    expect(done.textContent).toContain('MacBook now sets this computer up as you chose there (1 step)')
  })
})
