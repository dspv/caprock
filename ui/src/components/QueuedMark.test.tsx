/**
 * The queued mark on a session's sidebar row and tab (owner, 2026-12-02: a
 * Fix CI queued for a busy session showed nowhere but the CI row): drawn
 * while messages wait in its queue, gone once they went in; fed by the
 * queue the app's own send answered with, and by the live socket's frames.
 */
import { act, render } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import { forgetAppSends, sendFromApp } from '@/lib/appSend'
import { forgetQueuedMarks, noteQueue } from '@/lib/queuedMarks'
import { QueuedMark } from './QueuedMark'
import { SentToast } from './SentToast'

afterEach(() => { forgetQueuedMarks(); forgetAppSends(); vi.restoreAllMocks() })

describe('QueuedMark', () => {
  it('shows while messages wait, with their count past one, and goes once they went in', () => {
    render(<QueuedMark sessionId="s1" />)
    expect(document.querySelector('[data-queued-mark]')).toBeNull()
    act(() => noteQueue({ session_id: 's1', messages: [{ id: 1 }] as never, waiting: 'turn' }))
    const mark = document.querySelector('[data-queued-mark]')!
    expect(mark).toHaveAttribute('data-queued-mark', '1')
    expect(mark).toHaveAttribute('aria-label', '1 message waits in this session’s queue: it goes in when the current turn ends')
    expect(mark).toHaveTextContent('')
    act(() => noteQueue({ session_id: 's1', messages: [{ id: 1 }, { id: 2 }] as never, waiting: 'turn' }))
    expect(document.querySelector('[data-queued-mark]')).toHaveTextContent('2')
    // Another session's queue is not this one's.
    act(() => noteQueue({ session_id: 's2', messages: [], waiting: '' }))
    expect(document.querySelector('[data-queued-mark]')).toHaveTextContent('2')
    act(() => noteQueue({ session_id: 's1', messages: null, waiting: '' }))
    expect(document.querySelector('[data-queued-mark]')).toBeNull()
  })

  it('a Fix CI queued through the app marks its session at once, frame or not', async () => {
    vi.spyOn(api, 'queueSend').mockResolvedValue({ sent: false, queued: { id: 7 }, queue: { session_id: 's1', messages: [{ id: 7 }], waiting: 'turn' } } as never)
    render(<QueuedMark sessionId="s1" />)
    await act(async () => { await sendFromApp('s1', 'fix the CI', 'from CI · Fix CI on #9') })
    expect(document.querySelector('[data-queued-mark]')).toHaveAttribute('data-queued-mark', '1')
  })
})

describe('SentToast', () => {
  it('says where it went, and Show brings that session forward', () => {
    const onShow = vi.fn()
    const onClose = vi.fn()
    render(<SentToast note={{ text: 'Fix CI on #9: Sent to caprock', sessionId: 's1', at: 1 }} onShow={onShow} onClose={onClose} />)
    expect(document.querySelector('[data-sent-toast-text]')).toHaveTextContent('Fix CI on #9: Sent to caprock')
    act(() => { (document.querySelector('[data-sent-toast-show]') as HTMLButtonElement).click() })
    expect(onShow).toHaveBeenCalledWith('s1')
    expect(onClose).toHaveBeenCalled()
  })

  it('no session known: no Show', () => {
    render(<SentToast note={{ text: 'Started a new agent: #9 CI', at: 1 }} onShow={vi.fn()} onClose={vi.fn()} />)
    expect(document.querySelector('[data-sent-toast-show]')).toBeNull()
  })
})
