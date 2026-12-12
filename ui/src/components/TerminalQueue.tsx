/**
 * The session's message queue (ADR-053) by a terminal. The same bubbles as
 * the chat (QueuedList) on the same queue (lib/queue) with the same calls —
 * Edit, Cancel, Send now — so the views never differ, and only while the
 * queue holds something.
 *
 * - `TerminalQueue`: under the phone's and the dashboard's Terminal tab
 *   (components/Terminal.tsx), in the layout's flow, never over the
 *   terminal's rows, and scrolling itself past a few messages.
 * - `TerminalQueueChip`: the app's terminal pane (components/TerminalPane.tsx)
 *   — one small chip at the terminal's top-right corner, *1 message waits
 *   for the turn*, opening a popover with the messages. Nothing under the
 *   terminal (owner, 2026-12-12, translated: "never under the terminal;
 *   simplify"): a long hand-over had taken a third of the pane there.
 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errText, type QueueView, type QueueWaiting } from '@/lib/api'
import { useQueue } from '@/lib/queue'
import { QueuedList } from './QueuedList'

/** The queue and its three calls, with the daemon's refusal kept to show. */
function useQueueActions(sessionId: string) {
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
  const list = (compact: boolean) => (
    <QueuedList
      compact={compact}
      messages={q.messages}
      waiting={q.waiting}
      error={error}
      onEdit={(m, text) => act(() => api.queueEdit(sessionId, m.id, text))}
      onCancel={(m) => act(() => api.queueCancel(sessionId, m.id))}
      onSendNow={(m) => act(() => api.queueSendNow(sessionId, m.id))}
    />
  )
  return { q, list }
}

export function TerminalQueue({ sessionId, className = '' }: { sessionId: string; className?: string }) {
  const { q, list } = useQueueActions(sessionId)
  if (q.messages.length === 0) return null
  return (
    <div data-terminal-queue className={`max-h-[min(35vh,260px)] shrink-0 overflow-y-auto overscroll-contain px-2 ${className}`}>
      {list(false)}
    </div>
  )
}

/** The chip's words: how many messages the daemon holds, and for what. */
export function heldLabel(n: number, waiting: QueueWaiting): string {
  const what = n === 1 ? '1 message waits' : `${n} messages wait`
  if (waiting === 'permission' || waiting === 'question') return `${what} for the prompt`
  if (waiting === 'turn') return `${what} for the turn`
  return what
}

export function TerminalQueueChip({ sessionId, lower = false }: {
  sessionId: string
  /** Another badge holds the corner (reconnecting, find): sit under it. */
  lower?: boolean
}) {
  const { q, list } = useQueueActions(sessionId)
  const [open, setOpen] = useState(false)
  const wrap = useRef<HTMLDivElement>(null)
  const chip = useRef<HTMLButtonElement>(null)
  const n = q.messages.length
  useEffect(() => { if (n === 0) setOpen(false) }, [n])
  useEffect(() => {
    if (!open) return
    const away = (e: PointerEvent) => {
      if (wrap.current && !wrap.current.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', away)
    return () => document.removeEventListener('pointerdown', away)
  }, [open])
  if (n === 0) return null
  return (
    <div
      ref={wrap}
      data-terminal-queue
      className={`pointer-events-none absolute bottom-2 left-3 right-3 z-20 flex flex-col items-end gap-1 ${lower ? 'top-12' : 'top-2'}`}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && open) { e.stopPropagation(); setOpen(false); chip.current?.focus() }
      }}
    >
      <button
        ref={chip}
        type="button"
        data-queue-chip
        aria-expanded={open}
        aria-haspopup="dialog"
        title={open ? 'Hide the held messages' : 'Show the held messages: Edit, Cancel, Send now'}
        onClick={() => setOpen((o) => !o)}
        className="mono pointer-events-auto max-w-full shrink-0 truncate rounded-full border border-white/10 bg-black/40 px-2.5 py-1 text-[11px] text-white/80 backdrop-blur-sm hover:bg-black/55 hover:text-white app-fade-in"
      >
        {heldLabel(n, q.waiting)}
      </button>
      {open && (
        <div
          role="dialog"
          aria-label="Held messages"
          data-queue-popover
          className="pointer-events-auto min-h-0 w-full max-w-[440px] overflow-y-auto overscroll-contain rounded-[9px] border border-[var(--app-hairline-strong)] bg-panel px-2 shadow-[0_12px_32px_-14px_rgba(0,0,0,0.6)]"
        >
          {list(true)}
        </div>
      )}
    </div>
  )
}
