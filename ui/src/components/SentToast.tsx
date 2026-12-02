/**
 * The toast after Fix CI, Resolve conflict or master's Fix went somewhere
 * (owner, 2026-12-02, translated: "Fix CI → Confirm: nothing happens, I see
 * nothing"): the result line's own words — *Fix CI on #1042: Sent to caprock
 * — it starts after its current turn*, *Started a new agent: #1042 CI* —
 * and **Show**, which brings that session's tab forward. Drawn where the
 * app's other toasts are, for SENT_TOAST_MS.
 */
import { useEffect } from 'react'

/** How long it stays: long enough to read and reach Show. */
export const SENT_TOAST_MS = 10_000

export interface SentNote {
  text: string
  /** The session it went to, when known: Show brings it forward. */
  sessionId?: string
  /** Tells two notes with the same words apart, so each restarts the clock. */
  at: number
}

export function SentToast({ note, onShow, onClose }: { note: SentNote | null; onShow: (sessionId: string) => void; onClose: () => void }) {
  useEffect(() => {
    if (!note) return
    const t = window.setTimeout(onClose, SENT_TOAST_MS)
    return () => window.clearTimeout(t)
  }, [note, onClose])
  if (!note) return null
  const to = note.sessionId
  return (
    <div role="status" data-sent-toast className="app-fade-in pointer-events-none fixed inset-x-0 bottom-10 z-50 flex justify-center px-4">
      <p className="pointer-events-auto max-w-[620px] rounded-[10px] border border-[var(--app-hairline-strong)] bg-panel px-4 py-2.5 text-[12.5px] text-fg shadow-[0_16px_40px_-16px_rgba(0,0,0,0.5)]">
        <span data-sent-toast-text>{note.text}</span>
        {to && (
          <>
            {' · '}
            <button type="button" data-sent-toast-show onClick={() => { onShow(to); onClose() }} className="text-accent underline-offset-2 hover:underline">Show</button>
          </>
        )}
      </p>
    </div>
  )
}
