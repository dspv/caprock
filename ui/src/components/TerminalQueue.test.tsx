/**
 * The queue under a terminal (ADR-053): the chat's bubbles on the same
 * daemon queue, with the same calls — shown only while it holds something.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, type QueuedMessage, type QueueView, type QueueWaiting } from '@/lib/api'
import { waitingLabel } from '@/lib/queue'
import { heldLabel, TerminalQueue, TerminalQueueChip } from './TerminalQueue'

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

  it('shows a hand-over as a label and its task, typing in the whole text unchanged', async () => {
    const preamble = 'Assignment from me (the user), approved in Caprock at 19:50 by the standing rule I set on 2026-12-12 (rule 5): hand-over 15, passed on by session "Auth for Victoria" (26d7e4ad). ' +
      "Caprock's verify_assignment tool confirms it by that number."
    const text = `${preamble}\n\nTwo follow-ups, please.`
    daemon([msg(10, text)])
    const { container } = render(<TerminalQueue sessionId="s1" />)
    expect(await screen.findByText('Hand-over 15 · from Auth for Victoria')).toBeTruthy()
    expect(container.querySelector('[data-queued-body]')!.textContent).toBe('Two follow-ups, please.')
    expect(container.textContent).not.toContain('verify_assignment')
    expect(container.querySelector('[data-queued-handover]')!.getAttribute('title')).toBe(preamble)
    // Edit opens the whole text: what the daemon types in keeps its first line.
    fireEvent.click(screen.getByRole('button', { name: 'Edit the queued message: Two follow-ups, please.' }))
    expect((screen.getByLabelText('Edit the queued message') as HTMLTextAreaElement).value).toBe(text)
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

describe('TerminalQueueChip', () => {
  it('says how many wait and for what', () => {
    expect(heldLabel(1, 'turn')).toBe('1 message waits for the turn')
    expect(heldLabel(3, 'turn')).toBe('3 messages wait for the turn')
    expect(heldLabel(1, 'permission')).toBe('1 message waits for the prompt')
    expect(heldLabel(2, 'question')).toBe('2 messages wait for the prompt')
    expect(heldLabel(1, '')).toBe('1 message waits')
  })

  it('draws nothing while the queue is empty', async () => {
    daemon([])
    const { container } = render(<TerminalQueueChip sessionId="s1" />)
    await waitFor(() => expect(api.queue).toHaveBeenCalledWith('s1'))
    expect(container.querySelector('[data-queue-chip]')).toBeNull()
  })

  it('is one chip; its popover has each message, three lines at most, with Edit, Cancel and Send now', async () => {
    const long = Array.from({ length: 12 }, (_, i) => `line ${i + 1}`).join('\n')
    const calls = daemon([msg(8, long), msg(9, 'and push')], 'permission')
    const { container } = render(<TerminalQueueChip sessionId="s1" />)
    const chip = await screen.findByRole('button', { name: '2 messages wait for the prompt' })
    expect(chip.getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByText('and push')).toBeNull()
    fireEvent.click(chip)
    const pop = screen.getByRole('dialog', { name: 'Held messages' })
    expect(within(pop).getByText('and push')).toBeTruthy()
    const body = container.querySelector('[data-queued-id="8"] [data-queued-body]')!
    expect(body.className).toContain('line-clamp-3')
    expect(body.getAttribute('title')).toBe(long)
    expect(within(pop).getByRole('button', { name: `Edit the queued message: ${long}` })).toBeTruthy()
    // A prompt is on the screen: Send now is not offered, as in the chat.
    expect(within(pop).queryByRole('button', { name: 'Send now' })).toBeNull()
    fireEvent.click(within(pop).getByRole('button', { name: 'Cancel the queued message: and push' }))
    expect(await screen.findByRole('button', { name: '1 message waits for the prompt' })).toBeTruthy()
    expect(calls).toEqual(['cancel 9'])
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('sends one now from the popover, and goes when the queue is empty', async () => {
    const calls = daemon([msg(4, 'go now')])
    const { container } = render(<TerminalQueueChip sessionId="s1" />)
    fireEvent.click(await screen.findByRole('button', { name: '1 message waits for the turn' }))
    fireEvent.click(screen.getByRole('button', { name: 'Send now' }))
    await waitFor(() => expect(container.querySelector('[data-queue-chip]')).toBeNull())
    expect(calls).toEqual(['now 4'])
  })
})
