import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { LoopAlert } from '@/lib/api'

const h = vi.hoisted(() => ({ sent: [] as [string, string][], answer: { sent: false } as { sent: boolean } | Error, waiting: 'turn' as string }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      queueSend: async (id: string, text: string) => {
        h.sent.push([id, text])
        if (h.answer instanceof Error) throw h.answer
        return { ...h.answer, queue: { session_id: id, messages: [], waiting: h.waiting } }
      },
    },
  }
})

import { LoopAlertCard } from './LoopAlertCard'
import { loopHidden, resetLoopMutesForTest, sentLabel, tellAgentMessage } from '@/lib/loopalert'

const now = Date.parse('2026-10-14T11:00:00Z')
const a: LoopAlert = {
  kind: 'loop', session_id: 's1', tool: 'Bash', count: 5, window_min: 3,
  sample: 'Bash: python3 /private/tmp/claude-501/x/scratchpad/brain/p2e.py',
  first_ts: new Date(now - 300_000).toISOString(), last_ts: new Date(now - 150_000).toISOString(), ts: new Date(now - 150_000).toISOString(),
  tax_usd: 0.88,
}

beforeEach(() => { h.sent = []; h.answer = { sent: false }; h.waiting = 'turn'; localStorage.clear(); resetLoopMutesForTest() })

describe('LoopAlertCard', () => {
  it('says what happened, full command on hover, costs quiet', () => {
    render(<LoopAlertCard alert={a} project="caprock" owned sessionCostUSD={1886.75} now={now} openHref="#/session/s1" />)
    const card = screen.getByRole('alert')
    expect(card).toHaveTextContent('caprock ran the same command 5 times in 3 minutes')
    expect(screen.getByText('(python3 …/p2e.py)')).toHaveAttribute('title', 'python3 /private/tmp/claude-501/x/scratchpad/brain/p2e.py')
    expect(card).toHaveTextContent('$0.88 re-reading context')
    expect(card).toHaveTextContent('session total $1,886.75')
    // The two cap links are gone from the card's face.
    expect(card).not.toHaveTextContent(/\bcap\b/i)
  })

  it('on a session Caprock started: Tell the agent, Open session, Dismiss — in that order', () => {
    render(<LoopAlertCard alert={a} project="caprock" owned now={now} openHref="#/session/s1" />)
    const labels = Array.from(screen.getByRole('alert').querySelectorAll('button, a')).map((e) => e.textContent?.trim())
    expect(labels.slice(0, 3)).toEqual(['Tell the agent', 'Open session', 'Dismiss'])
  })

  // Rule 7: Caprock never types into a process it did not start.
  it('on a session Caprock did not start: no Tell the agent, Open session says why', () => {
    render(<LoopAlertCard alert={a} project="caprock" owned={false} now={now} openHref="#/session/s1" />)
    expect(screen.queryByRole('button', { name: 'Tell the agent' })).toBeNull()
    expect(screen.getByRole('link', { name: 'Open session' }).getAttribute('title')).toMatch(/didn't start this session/)
  })

  it('treats unknown ownership as not owned', () => {
    render(<LoopAlertCard alert={a} project="caprock" now={now} openHref="#/session/s1" />)
    expect(screen.queryByRole('button', { name: 'Tell the agent' })).toBeNull()
  })

  it('inside the session, a card it cannot act on says why', () => {
    render(<LoopAlertCard alert={a} project="" owned={false} now={now} />)
    expect(screen.queryByRole('link', { name: 'Open session' })).toBeNull()
    expect(screen.getByRole('alert')).toHaveTextContent(/never types into it/)
  })

  // Owner, 2026-12-01 (translated): no box of unreadable text — ask once,
  // the way Fix CI does, and send on Confirm.
  it('asks once, no textarea, and Confirm sends the heads-up once', async () => {
    render(<LoopAlertCard alert={a} project="caprock" owned now={now} openHref="#/session/s1" />)
    fireEvent.click(screen.getByRole('button', { name: 'Tell the agent' }))
    expect(screen.queryByRole('textbox')).toBeNull()
    expect(screen.getByRole('alert').querySelector('textarea')).toBeNull()
    expect(screen.getByText('Tell the agent?')).toHaveAttribute('title', tellAgentMessage(a))
    const yes = screen.getByRole('button', { name: 'Confirm' })
    expect(document.activeElement).toBe(yes)
    expect(h.sent).toHaveLength(0)
    await act(async () => { fireEvent.click(yes) })
    expect(h.sent).toEqual([['s1', tellAgentMessage(a)]])
    expect(screen.getByRole('status')).toHaveTextContent('Will send when it finishes this turn')
    // The question closes and focus goes back to the button.
    expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Tell the agent' }))
  })

  it('says when it went straight in', async () => {
    h.answer = { sent: true }
    render(<LoopAlertCard alert={a} project="caprock" owned now={now} openHref="#/session/s1" />)
    fireEvent.click(screen.getByRole('button', { name: 'Tell the agent' }))
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Confirm' })) })
    expect(h.sent).toHaveLength(1)
    expect(screen.getByRole('status')).toHaveTextContent('Sent to the agent')
  })

  it('Cancel and Esc send nothing', () => {
    render(<LoopAlertCard alert={a} project="caprock" owned now={now} openHref="#/session/s1" />)
    fireEvent.click(screen.getByRole('button', { name: 'Tell the agent' }))
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Tell the agent' }))
    fireEvent.keyDown(screen.getByRole('button', { name: 'Confirm' }), { key: 'Escape' })
    expect(screen.queryByRole('button', { name: 'Confirm' })).toBeNull()
    expect(h.sent).toHaveLength(0)
    expect(screen.queryByRole('status')).toBeNull()
  })

  it('says when the queue refused it', async () => {
    h.answer = new Error('409 Conflict')
    render(<LoopAlertCard alert={a} project="caprock" owned now={now} openHref="#/session/s1" />)
    fireEvent.click(screen.getByRole('button', { name: 'Tell the agent' }))
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Confirm' })) })
    expect(h.sent).toHaveLength(1)
    expect(screen.getByRole('status')).toHaveTextContent('Not sent: 409 Conflict')
  })

  it('says what a held message waits for', async () => {
    h.waiting = 'permission'
    render(<LoopAlertCard alert={a} project="caprock" owned now={now} openHref="#/session/s1" />)
    fireEvent.click(screen.getByRole('button', { name: 'Tell the agent' }))
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Confirm' })) })
    expect(screen.getByRole('status')).toHaveTextContent('Will send once the permission prompt is answered')
    expect(sentLabel(false, 'turn')).toBe('Will send when it finishes this turn')
    expect(sentLabel(false, 'question')).toBe('Will send once its question is answered')
    expect(sentLabel(true, 'turn')).toBe('Sent to the agent')
  })

  // The 2026-10-17 report: "Tell agent", then Dismiss, and the text was in
  // the chat unsent. Dismiss never sends — not after a cancel, not twice.
  it('dismiss never sends', async () => {
    const first = render(<LoopAlertCard alert={a} project="caprock" owned now={now} openHref="#/session/s1" />)
    fireEvent.click(screen.getByRole('button', { name: 'Tell the agent' }))
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    fireEvent.click(screen.getByRole('button', { name: /^Dismiss$/ }))
    expect(h.sent).toHaveLength(0)
    first.unmount()

    resetLoopMutesForTest()
    render(<LoopAlertCard alert={a} project="caprock" owned now={now} openHref="#/session/s1" />)
    fireEvent.click(screen.getByRole('button', { name: 'Tell the agent' }))
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Confirm' })) })
    fireEvent.click(screen.getByRole('button', { name: /^Dismiss$/ }))
    expect(h.sent).toHaveLength(1)
  })


  it('dismiss puts it away and tells the caller', () => {
    const onDismiss = vi.fn()
    render(<LoopAlertCard alert={a} project="caprock" owned now={now} openHref="#/session/s1" onDismiss={onDismiss} />)
    fireEvent.click(screen.getByRole('button', { name: /^Dismiss$/ }))
    expect(onDismiss).toHaveBeenCalled()
    expect(loopHidden(a)).toBe(true)
  })

  it('the dismiss menu mutes this command and holds the one cap link', () => {
    render(<LoopAlertCard alert={a} project="caprock" owned now={now} openHref="#/session/s1" />)
    fireEvent.click(screen.getByRole('button', { name: 'More ways to dismiss' }))
    expect(screen.getAllByRole('menuitem', { name: /spending cap/ })).toHaveLength(1)
    fireEvent.click(screen.getByRole('menuitem', { name: "Don't warn about this command again in this session" }))
    expect(loopHidden({ ...a, ts: new Date(now).toISOString() })).toBe(true)
  })
})
