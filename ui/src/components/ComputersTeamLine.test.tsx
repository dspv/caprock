/**
 * The line at the foot of the Computers list: shown with two computers, not
 * with one, never on a Teams computer, a paired device or before a status is
 * read, and *Hide* is 90 days that answer no strip.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { ComputersTeamLine } from './ComputersTeamLine'
import { Computers } from './Computers'
import { api, type PairState } from '@/lib/api'
import { machinesApi, type Machine } from '@/lib/machines'
import { onAnswer, promptAt, resetPrompts } from '@/lib/prompts'
import { TEAMS_COMPUTERS_URL } from '@/lib/nudges'
import { noteStatus, resetStatusSeen } from '@/lib/teamsSeen'

const NOW = Date.parse('2026-12-26T12:00:00Z')
const DAY = 24 * 60 * 60 * 1000
const TEXT = "These are your computers. Caprock for Teams shows every developer's agents on every machine, on a server your company runs."

const show = (over: { computers?: number; enrolled?: boolean; now?: number } = {}) =>
  render(<ComputersTeamLine computers={2} enrolled={false} now={NOW} {...over} />)

beforeEach(() => { resetPrompts(); localStorage.clear(); resetStatusSeen(); vi.restoreAllMocks() })
afterEach(cleanup)

describe('ComputersTeamLine', () => {
  it('is shown with two computers and opens the page with its own ref', () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    const { container } = show()
    expect(container.textContent).toContain(TEXT)
    fireEvent.click(screen.getByRole('button', { name: 'Free for up to 5 developers' }))
    expect(TEAMS_COMPUTERS_URL).toBe('https://caprock.dev/teams/?ref=app-computers')
    expect(open).toHaveBeenCalledWith(TEAMS_COMPUTERS_URL, '_blank', 'noopener')
  })

  it('is hidden with one computer', () => {
    expect(show({ computers: 1 }).container.textContent).toBe('')
  })

  it('is hidden on a computer in a Teams server, or before that is known', () => {
    expect(show({ enrolled: true }).container.textContent).toBe('')
  })

  it('is hidden on a paired device', () => {
    localStorage.setItem('caprock.device.token', 't')
    expect(show().container.textContent).toBe('')
  })

  it('Hide is 90 days, noted as a prompt that answers no strip', () => {
    const answers: string[] = []
    const off = onAnswer((kind) => { answers.push(kind) })
    const first = show()
    fireEvent.click(screen.getByRole('button', { name: 'Hide' }))
    expect(promptAt('teams-computers-hidden')).toBe(NOW)
    expect(answers).toEqual([])
    off()
    first.unmount()
    const later = show({ now: NOW + 89 * DAY })
    expect(later.container.textContent).toBe('')
    later.unmount()
    expect(show({ now: NOW + 90 * DAY }).container.textContent).not.toBe('')
  })
})

describe('in the Computers section', () => {
  const mini: Machine = { id: 'm1', name: 'Mac mini', relay: 'wss://relay.example', added_at: 1, status: 'online', kind: 'machine', role: 'controller', version: '0.133.0', streams: 0, last_seen: Date.now() }
  const server: Machine = { ...mini, id: 'srv', name: 'Hetzner box', server: true }
  const setup = (machines: Machine[]) => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => new Response('{}', { status: 404 }))
    vi.spyOn(api, 'pairState').mockResolvedValue({ enabled: false, devices: [] } as PairState)
    vi.spyOn(machinesApi, 'list').mockResolvedValue(machines)
  }

  it('stands under the list with this computer and one more, once a status says it is no Teams computer', async () => {
    setup([mini])
    noteStatus({ teams: undefined })
    const { container } = render(<Computers />)
    await screen.findByTitle('Mac mini')
    expect(container.querySelector('[data-computers-team]')?.textContent).toContain(TEXT)
  })

  it('does not stand with only this computer (servers are left out), nor before a status is read', async () => {
    setup([server])
    noteStatus({ teams: undefined })
    const alone = render(<Computers />)
    await screen.findByText('· this one')
    await Promise.resolve()
    expect(alone.container.querySelector('[data-computers-team]')).toBeNull()
    alone.unmount()
    resetStatusSeen()
    setup([mini])
    const unknown = render(<Computers />)
    await screen.findByTitle('Mac mini')
    expect(unknown.container.querySelector('[data-computers-team]')).toBeNull()
  })
})
