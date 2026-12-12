/**
 * Messages waiting for the turn to end (ADR-053), under the conversation as
 * ordinary outgoing bubbles. Send already did the deciding: the daemon types
 * the oldest in by itself when the turn ends, so nothing here asks for a
 * choice. Under each bubble one muted line says what it waits for, with
 * small text links (Send now, Edit, Cancel) kept secondary; Send now is not
 * offered while a prompt or a question is on the screen.
 *
 * An approved hand-over shows its number and asker as a small label, not
 * the daemon's first line for the agent (lib/handover `assignmentOf`); what
 * is typed in stays the whole text. `compact` is the terminal chip's popover
 * (TerminalQueueChip): rows across its width, each at most three lines.
 */
import { useState } from 'react'
import type { QueuedMessage, QueueWaiting } from '@/lib/api'
import { assignmentLabel, assignmentOf } from '@/lib/handover'
import { waitingLabel } from '@/lib/queue'

export function QueuedList({ messages, waiting, error, onEdit, onCancel, onSendNow, onSendAsAnswer, originOf, compact = false }: {
  /** Where the app sent one from, when it did in this window (lib/appSend). */
  originOf?: (text: string) => string | undefined
  /** In the terminal chip's popover: full-width rows, three lines each. */
  compact?: boolean
  messages: readonly QueuedMessage[]
  waiting: QueueWaiting
  error: string
  onEdit: (m: QueuedMessage, text: string) => Promise<boolean>
  onCancel: (m: QueuedMessage) => Promise<boolean>
  onSendNow: (m: QueuedMessage) => Promise<boolean>
  /** Given while the question the queue waits on can be answered from the
   *  chat: the message goes as the answer (its Other row) instead of
   *  waiting for the terminal (ADR-096, 2026-12-07). */
  onSendAsAnswer?: (m: QueuedMessage) => Promise<boolean>
}) {
  const prompt = waiting === 'permission' || waiting === 'question'
  const asAnswer = waiting === 'question' ? onSendAsAnswer : undefined
  return (
    <section aria-label="Queued messages" aria-live="polite" className="grid gap-1.5 py-1.5" data-chat-queue>
      {messages.map((m, i) => (
        <QueuedBubble key={m.id} m={m} origin={originOf?.(m.text)} n={i + 1} total={messages.length} waiting={waiting} sendNow={!prompt} onEdit={onEdit} onCancel={onCancel} onSendNow={onSendNow} onSendAsAnswer={asAnswer} compact={compact} />
      ))}
      {error && <div role="alert" className={`${compact ? 'text-left' : 'text-right'} text-[12px] text-danger`}>{error}</div>}
    </section>
  )
}

/** Under a queued message while the question it waits on can be answered here. */
const ASKED_LABEL = 'Waiting: the agent asked a question'

const BTN ='min-h-[32px] px-1 text-[12px] text-fg-muted underline underline-offset-2 hover:text-fg disabled:opacity-50'

function QueuedBubble({ m, origin, n, total, waiting, sendNow, onEdit, onCancel, onSendNow, onSendAsAnswer, compact }: {
  compact: boolean
  origin?: string
  m: QueuedMessage
  n: number
  total: number
  waiting: QueueWaiting
  sendNow: boolean
  onEdit: (m: QueuedMessage, text: string) => Promise<boolean>
  onCancel: (m: QueuedMessage) => Promise<boolean>
  onSendNow: (m: QueuedMessage) => Promise<boolean>
  onSendAsAnswer?: (m: QueuedMessage) => Promise<boolean>
}) {
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState(m.text)
  const [busy, setBusy] = useState(false)
  const run = async (f: () => Promise<boolean>, after?: () => void) => {
    setBusy(true)
    try {
      if (await f()) after?.()
    } finally {
      setBusy(false)
    }
  }
  const save = () => void run(() => onEdit(m, draft), () => setEditing(false))
  const discard = () => { setEditing(false); setDraft(m.text) }
  const handover = assignmentOf(m.text)
  const body = handover ? handover.body : m.text
  return (
    <div data-queued-id={m.id} className={compact ? 'flex' : 'flex justify-end'}>
      <div className={compact
        ? 'grid w-full min-w-0 gap-1 rounded-[6px] bg-panel-2 px-2.5 py-1.5 text-[13px] leading-[19px] text-fg'
        : 'grid max-w-[85%] min-w-0 gap-1.5 rounded-[12px] rounded-br-[4px] border border-border-strong bg-panel-2 px-3 py-2 text-[14px] leading-relaxed text-fg'}>
        {origin && <div className="text-[11px] text-fg-faint" data-queued-origin>{origin}</div>}
        {handover && (
          <div className="truncate text-[11px] text-fg-faint" data-queued-handover title={handover.preamble}>{assignmentLabel(handover)}</div>
        )}
        {m.via === 'telegram' && <div className="text-[11px] text-fg-faint" data-via="telegram">from Telegram</div>}
        {editing ? (
          <textarea
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape') { e.preventDefault(); discard() }
              if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) { e.preventDefault(); save() }
            }}
            aria-label="Edit the queued message"
            rows={Math.min(6, Math.max(2, draft.split('\n').length))}
            autoFocus
            className="input w-full min-w-[min(220px,60vw)] resize-y"
            style={{ fontSize: 16, lineHeight: '22px' }}
          />
        ) : (
          <div data-queued-body className={`whitespace-pre-wrap [overflow-wrap:anywhere] ${compact ? 'line-clamp-3' : ''}`} title={compact ? body : undefined}>{body}</div>
        )}
        <div className="flex flex-wrap items-center justify-end gap-x-2 text-[11.5px] text-fg-faint">
          {!editing && <span className="mr-auto">{onSendAsAnswer ? ASKED_LABEL : waitingLabel(waiting)}{total > 1 ? ` · ${n} of ${total}` : ''}</span>}
          {editing ? (
            <>
              <button type="button" className="min-h-[44px] sm:min-h-[30px] rounded-sm border border-border-strong px-3 text-[13px] text-fg disabled:opacity-50" disabled={busy} onClick={discard}>Discard changes</button>
              <button
                type="button"
                className="min-h-[44px] sm:min-h-[30px] rounded-sm bg-accent px-3 text-[13px] font-medium text-bg hover:brightness-110 disabled:opacity-50"
                disabled={busy || !draft.trim()}
                onClick={save}
              >
                Save
              </button>
            </>
          ) : (
            <>
              <button type="button" className={BTN} disabled={busy} onClick={() => { setDraft(m.text); setEditing(true) }} aria-label={`Edit the queued message: ${body}`}>Edit</button>
              <button type="button" className={BTN} disabled={busy} onClick={() => void run(() => onCancel(m))} aria-label={`Cancel the queued message: ${body}`}>Cancel</button>
              {onSendAsAnswer && (
                <button
                  type="button"
                  className="min-h-[44px] px-1 text-[12px] font-medium text-accent underline underline-offset-2 hover:brightness-110 disabled:opacity-50 sm:min-h-[32px]"
                  disabled={busy}
                  title="Answer the agent's question with this message, as its Other answer"
                  onClick={() => void run(() => onSendAsAnswer(m))}
                >
                  Send as answer
                </button>
              )}
              {sendNow && (
                <button
                  type="button"
                  className={BTN}
                  disabled={busy}
                  title="Type it in now, without waiting for the turn to end"
                  onClick={() => void run(() => onSendNow(m))}
                >
                  Send now
                </button>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  )
}
