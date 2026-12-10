/**
 * The queue under a terminal (ADR-053): the chat's bubbles on the same
 * daemon queue, with the same calls — shown only while it holds something.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, type QueuedMessage, type QueueView, type QueueWaiting } from '@/lib/api'
import { waitingLabel } from '@/lib/queue'
import { TerminalQueue } from './TerminalQueue'

const msg = (id: number, text: string): QueuedMessage => ({ id, session_id: 's1', text, created_at: 0, updated_at: 0 })

function daemon(initial: QueuedMessage[], waiting: QueueWaiting = 'turn') {
  let list = [...initial]
  const view = (): QueueView => ({ session_id: 's1', messages: [...list], waiting })
  const calls: string[] = []
  vi.spyOn(api, 'queue').mockImplementation(async () => view())
  vi.spyOn(api, 'queueEdit').mockImplementation(async (_id, qid, text) => {
    calls.push(`edit ${qid} ${text}`)
    list = list.map((m) => (m.id === qid ? { ...m, text } : m))
    return view()
  })
  vi.spyOn(api, 'queueCancel').mockImplementation(async (_id, qid) => {
    calls.push(`cancel ${qid}`)
    list = list.filter((m) => m.id !== qid)
    return view()
  })
  vi.spyOn(api, 'queueSendNow').mockImplementation(async (_id, qid) => {
    calls.push(`now ${qid}`)
    list = list.filter((m) => m.id !== qid)
    return view()
  })
  return calls
}

afterEach(() => { vi.restoreAllMocks() })

describe('TerminalQueue', () => {
  it('draws nothing while the queue is empty', async () => {
    daemon([])
    const { container } = render(<TerminalQueue sessionId="s1" />)
    await waitFor(() => expect(api.queue).toHaveBeenCalledWith('s1'))
    expect(container.querySelector('[data-terminal-queue]')).toBeNull()
    expect(screen.queryByRole('region', { name: 'Queued messages' })).toBeNull()
  })

  it('shows each queued message with what it waits for, as the chat does', async () => {
    daemon([msg(1, 'run the tests'), msg(2, 'then push')])
    render(<TerminalQueue sessionId="s1" />)
    expect(await screen.findByText('run the tests')).toBeTruthy()
    expect(screen.getByText('then push')).toBeTruthy()
    expect(screen.getByText(`${waitingLabel('turn')} · 1 of 2`)).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Edit the queued message: run the tests' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Cancel the queued message: then push' })).toBeTruthy()
    expect(screen.getAllByRole('button', { name: 'Send now' })).toHaveLength(2)
  })

  it('still shows the queue when the turn ended on a limit, with Send now', async () => {
    // A rate limit ends the turn with a StopFailure, which delivers nothing:
    // the daemon reports no running turn, and the messages stay.
    daemon([msg(1, 'carry on after the reset')], '')
    render(<TerminalQueue sessionId="s1" />)
    expect(await screen.findByText('carry on after the reset')).toBeTruthy()
    expect(screen.getByText(waitingLabel(''))).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Send now' })).toBeTruthy()
  })

  it('edits through the same call as the chat', async () => {
    const calls = daemon([msg(7, 'old words')])
    render(<TerminalQueue sessionId="s1" />)
    fireEvent.click(await screen.findByRole('button', { name: 'Edit the queued message: old words' }))
    fireEvent.change(screen.getByLabelText('Edit the queued message'), { target: { value: 'new words' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(await screen.findByText('new words')).toBeTruthy()
    expect(calls).toEqual(['edit 7 new words'])
    expect(api.queueEdit).toHaveBeenCalledWith('s1', 7, 'new words')
  })

  it('cancels the last one, and the strip goes with it', async () => {
    const calls = daemon([msg(3, 'never mind')])
    const { container } = render(<TerminalQueue sessionId="s1" />)
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel the queued message: never mind' }))
    await waitFor(() => expect(container.querySelector('[data-terminal-queue]')).toBeNull())
    expect(calls).toEqual(['cancel 3'])
    expect(api.queueCancel).toHaveBeenCalledWith('s1', 3)
  })

  it('sends one now through the same call as the chat', async () => {
    const calls = daemon([msg(4, 'go now'), msg(5, 'later')])
    render(<TerminalQueue sessionId="s1" />)
    await screen.findByText('go now')
    fireEvent.click(screen.getAllByRole('button', { name: 'Send now' })[0]!)
    await waitFor(() => expect(screen.queryByText('go now')).toBeNull())
    expect(screen.getByText('later')).toBeTruthy()
    expect(calls).toEqual(['now 4'])
  })

  it('says why when the daemon refuses, and keeps the message', async () => {
    daemon([msg(6, 'stays')])
    vi.mocked(api.queueCancel).mockRejectedValueOnce(new Error('daemon unreachable'))
    render(<TerminalQueue sessionId="s1" />)
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel the queued message: stays' }))
    expect(await screen.findByRole('alert')).toBeTruthy()
    expect(screen.getByText('stays')).toBeTruthy()
  })
})
