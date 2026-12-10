/**
 * The session's message queue (ADR-053) under a terminal: the phone's and
 * the dashboard's Terminal tab (components/Terminal.tsx) and the app's
 * terminal pane (components/TerminalPane.tsx). The same bubbles as the chat
 * (QueuedList) on the same queue (lib/queue) with the same calls — Edit,
 * Cancel, Send now — so the two views never differ. Only while the queue
 * holds something; in the layout's flow, never over the terminal's rows,
 * and scrolling itself past a few messages.
 */
import { useCallback, useState } from 'react'
import { api, errText, type QueueView } from '@/lib/api'
import { useQueue } from '@/lib/queue'
import { QueuedList } from './QueuedList'

export function TerminalQueue({ sessionId, className = '' }: { sessionId: string; className?: string }) {
  const q = useQueue(sessionId)
  const apply = q.apply
  const [error, setError] = useState('')
  const act = useCallback(async (f: () => Promise<QueueView>): Promise<boolean> => {
    try {
      apply(await f())
      setError('')
      return true
    } catch (e) {
      setError(errText(e))
      return false
    }
  }, [apply])
  if (q.messages.length === 0) return null
  return (
    <div data-terminal-queue className={`max-h-[min(35vh,260px)] shrink-0 overflow-y-auto overscroll-contain px-2 ${className}`}>
      <QueuedList
        messages={q.messages}
        waiting={q.waiting}
        error={error}
        onEdit={(m, text) => act(() => api.queueEdit(sessionId, m.id, text))}
        onCancel={(m) => act(() => api.queueCancel(sessionId, m.id))}
        onSendNow={(m) => act(() => api.queueSendNow(sessionId, m.id))}
      />
    </div>
  )
}
