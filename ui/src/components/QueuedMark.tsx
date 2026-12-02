/**
 * The queued mark on a session's sidebar row and its tab (lib/queuedMarks):
 * a small speech bubble in the accent colour while messages wait in its
 * queue, their count beside it when more than one — a Fix CI or a message
 * typed in the chat while the agent was busy (owner, 2026-12-02). Nothing
 * when none waits.
 */
import { memo } from 'react'
import { queuedTitle, useQueuedCount } from '@/lib/queuedMarks'

export const QueuedMark = memo(function QueuedMark({ sessionId }: { sessionId: string | undefined }) {
  const n = useQueuedCount(sessionId)
  if (n === 0) return null
  const why = queuedTitle(n)
  return (
    <span data-queued-mark={n} role="img" aria-label={why} title={why} className="flex shrink-0 items-center gap-0.5 text-[10.5px] leading-none text-accent">
      <svg width="11" height="10" viewBox="0 0 11 10" aria-hidden="true">
        <path d="M1.5 1h8a.5.5 0 0 1 .5.5v5a.5.5 0 0 1-.5.5H5L2.5 9V7h-1a.5.5 0 0 1-.5-.5v-5a.5.5 0 0 1 .5-.5z" fill="none" stroke="currentColor" strokeWidth="1.1" strokeLinejoin="round" />
        <path d="M3.5 4h4" stroke="currentColor" strokeWidth="1.1" strokeLinecap="round" />
      </svg>
      {n > 1 && <span className="num">{n}</span>}
    </span>
  )
})
