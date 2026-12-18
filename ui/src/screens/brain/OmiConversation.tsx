/**
 * The Omi conversation behind a memory (ADR-128, amended 2026-12-18): the
 * rest of Omi's summary when the memory holds only its start, and *Show what
 * was said*, which reads the transcript from Omi a page at a time. It is
 * shown and kept nowhere.
 */
import { useEffect, useState } from 'react'
import { api, errText } from '@/lib/api'

const QUIET = 'justify-self-start rounded-[6px] border border-border px-2.5 py-1 text-[12px] text-fg-muted hover:text-fg disabled:opacity-50'

export function OmiConversationBody({ memory, shown }: { memory: number; shown: string }) {
  const [overview, setOverview] = useState('')
  const [pages, setPages] = useState<string[]>([])
  const [next, setNext] = useState<string | undefined>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => {
    let live = true
    api.omiConversation(memory, false).then((c) => { if (live) setOverview(c.overview) }, () => { /* the memory itself is shown */ })
    return () => { live = false }
  }, [memory])
  const read = async () => {
    setBusy(true)
    setError('')
    try {
      const c = await api.omiConversation(memory, true, next)
      if (c.transcript_error) {
        setError(c.transcript_error)
        return
      }
      setPages((p) => [...p, c.transcript])
      setNext(c.next_cursor)
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <section aria-label="Omi conversation" className="grid grid-cols-[minmax(0,1fr)] gap-2" data-omi-conversation>
      {overview.length > shown.length && (
        <details>
          <summary className="cursor-pointer text-[12px] text-fg-muted hover:text-fg">The whole summary</summary>
          <p className="mt-1 whitespace-pre-wrap text-[13px] leading-relaxed text-fg-muted [overflow-wrap:anywhere]">{overview}</p>
        </details>
      )}
      {pages.length > 0 && (
        <div className="max-h-[320px] overflow-y-auto whitespace-pre-wrap rounded-[7px] border border-border p-2 text-[12.5px] leading-relaxed text-fg-muted [overflow-wrap:anywhere]" tabIndex={0} aria-label="What was said" data-omi-transcript>
          {pages.join('\n').trim() || 'Omi has no transcript of it.'}
        </div>
      )}
      {(pages.length === 0 || next) && (
        <button type="button" className={QUIET} disabled={busy} onClick={() => void read()} title="Read from Omi now; Caprock does not keep it" data-omi-said>
          {busy ? 'Reading from Omi…' : pages.length === 0 ? 'Show what was said' : 'Read on'}
        </button>
      )}
      {error && <p role="alert" className="text-[12px] text-danger [overflow-wrap:anywhere]">{error}</p>}
    </section>
  )
}
