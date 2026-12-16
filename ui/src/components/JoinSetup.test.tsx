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
    expect(region.querySelector('[data-join-setup-line]')!.textContent).toBe('1 of 3 · Node.js…')
    expect(region.querySelector('[data-join-step="tool:node"]')!.getAttribute('data-state')).toBe('running')
    // A thin bar, done of counted, and the line that it goes on by itself.
    const bar = region.querySelector('[role="progressbar"]')!
    expect([bar.getAttribute('aria-valuenow'), bar.getAttribute('aria-valuemax')]).toEqual(['1', '3'])
    expect(region.textContent).toContain('It runs on Win PC by itself — you can switch tabs or close this.')
    expect(region.textContent).not.toContain('closing this page stops nothing')
    await vi.waitFor(() => expect(running).toHaveBeenLastCalledWith(true))
  })

  it('once over with steps left, hands them to the live checklist on the page instead of a frozen list', async () => {
    const steps: JoinStep[] = [
      { id: 'tool:git', kind: 'tool', label: 'Git', state: 'failed', detail: 'Not installed: xcode-select: note: install requested for command line developer tools' },
      { id: 'tool:node', kind: 'tool', label: 'Node.js', state: 'ok' },
    ]
    vi.spyOn(joinApi, 'setup').mockResolvedValue({ steps, done: true, failed: 1 })
    render(<JoinSetup id="m5" name="MBP-M5" needsHere={false} />)
    const region = await screen.findByRole('region', { name: 'Setting up MBP-M5' })
    expect(region.getAttribute('data-join-setup')).toBe('handed')
    expect(region.textContent).toContain("The key's setup is over")
    expect(region.querySelectorAll('[data-join-step]')).toHaveLength(0)
    expect(region.textContent).not.toContain('is set up')
    expect(region.textContent).not.toContain('xcode-select')
    expect(screen.getByRole('button', { name: 'Go to the checklist' })).toBeTruthy()
  })

  it('never says "is set up" while a step failed or waits', () => {
    const ok: JoinStep = { id: 'tool:git', kind: 'tool', label: 'Git', state: 'ok' }
    const skipped: JoinStep = { id: 'bypass', kind: 'bypass', label: 'Bypass', state: 'skipped' }
    const failed: JoinStep = { id: 'repo:1', kind: 'repo', label: 'Clone app', state: 'failed' }
    const waits: JoinStep = { id: 'tool:gh', kind: 'tool', label: 'GitHub CLI', state: 'pending', waits: 'homebrew' }
    expect(joinSetupLine({ steps: [ok, skipped], done: true }, 'MBP')).toEqual({ title: 'MBP is set up', line: '1 of 1 done' })
    expect(joinSetupLine({ steps: [ok, failed, waits], done: true, needs: ['homebrew'] }, 'MBP')).toEqual({ title: 'MBP is almost ready', line: '2 things need you' })
    expect(joinSetupLine({ steps: [ok, waits], done: false, needs: ['homebrew'] }, 'MBP')).toEqual({ title: 'Setting up MBP', line: '1 of 2 · 1 thing needs you' })
  })

  it('a step that waits is grey and calm; the person\'s own steps are numbered with the command and Copy', async () => {
    const steps: JoinStep[] = [
      { id: 'tool:git', kind: 'tool', label: 'Git', state: 'pending', waits: 'command_line_tools', detail: 'raw' },
      { id: 'tool:gh', kind: 'tool', label: 'GitHub CLI', state: 'pending', waits: 'homebrew' },
      { id: 'sign_in:git', kind: 'sign_in', label: 'Git name and email', state: 'pending', waits: 'git' },
      { id: 'sign_in:github', kind: 'sign_in', label: 'GitHub sign-in', state: 'pending', waits: 'gh' },
    ]
    vi.spyOn(joinApi, 'setup').mockResolvedValue({ steps, done: false, waiting: true, needs: ['command_line_tools', 'homebrew'] })
    const running = vi.fn()
    const held = vi.fn()
    render(<JoinSetup id="m5" name="MBP-M5" onRunning={running} onHeld={held} />)
    const region = await screen.findByRole('region', { name: 'Setting up MBP-M5' })
    const text = (id: string) => region.querySelector(`[data-join-step="${id}"]`)!.textContent
    expect(text('tool:gh')).toContain('Waits for Homebrew')
    expect(text('sign_in:git')).toContain('Waits for Git')
    expect(text('sign_in:github')).toContain('Waits for the GitHub CLI')
    expect(region.querySelectorAll('.text-danger')).toHaveLength(0)
    const needs = [...region.querySelectorAll('[data-need-there]')].map((n) => n.textContent)
    expect(needs[0]).toContain('1.On MBP-M5: click Install in the Command Line Tools window')
    expect(needs[1]).toContain('2.On MBP-M5: install Homebrew')
    expect(region.querySelector('[data-need-command]')!.textContent).toBe('/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"')
    // Only waiting for the person: the page's own checklist may run, but leaves the plan's steps to it.
    await vi.waitFor(() => expect(running).toHaveBeenLastCalledWith(false))
    expect(held).toHaveBeenLastCalledWith(['git', 'gh', 'git_identity', 'gh_auth'])
    expect(/\p{Extended_Pictographic}/u.test(region.textContent ?? '')).toBe(false)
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
