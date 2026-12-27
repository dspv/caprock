/**
 * Notes — search everything Claude has ever told you, across every session.
 *
 * The question people actually have is "which session was it where Claude
 * explained the SSO thing?", not "show me session 17". Without this the answer
 * lived in terminal scrollback, so people kept a notepad beside the terminal or
 * re-derived the same conclusion in a fresh session.
 *
 * Everything stays on the machine: this searches the local SQLite file.
 */
import { useEffect, useState } from 'react'
import { api } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { useNow } from '@/screens/Now'
import { NoteCard } from '@/components/Notes'
import type { AssistantNote } from '@/lib/api'
import { Empty, Skeleton } from '@/components/ui'
import { HandoffEffect } from '@/components/HandoffEffect'
import { MovingLine } from '@/components/MoveNotice'
import { dateWords } from '../lib/dateformat'

/** Notes per page. Large enough to be worth a request, small enough to render. */
const PAGE = 200

export function NotesScreen() {
  const [input, setInput] = useState('')
  const [query, setQuery] = useState('')
  const now = useNow(30000)
  const [includeShort, setIncludeShort] = useState(false)
  const q = useApi(() => api.searchNotes(query, PAGE), [query], { live: false, intervalMs: 0 })
  // How far back this goes, from the daemon rather than guessed. "Since 24 May"
  // answers "how much is in here" in three words, and it is measured.
  const st = useApi(() => api.status(), [], { live: false })
  const since = st.data?.memory?.held
    ? dateWords(new Date(st.data.memory.held), undefined, { day: 'numeric', month: 'long' })
    : ''

  // Older pages, appended as the reader asks for them. A fixed window looked
  // like data loss: on a busy machine 500 notes is half a day, so the list
  // jumped from "22h ago" straight to "30d ago" with nothing between, and the
  // gap read as missing history rather than as an unfetched page.
  const [older, setOlder] = useState<AssistantNote[]>([])
  const [loadingMore, setLoadingMore] = useState(false)
  const [exhausted, setExhausted] = useState(false)
  useEffect(() => {
    setOlder([])
    setExhausted(false)
  }, [query])

  const all = [...(q.data ?? []), ...older]

  async function loadOlder() {
    const last = all[all.length - 1]
    if (!last || loadingMore) return
    setLoadingMore(true)
    try {
      const page = await api.searchNotes(query, PAGE, last.event_id)
      if (page.length === 0) setExhausted(true)
      else setOlder((cur) => [...cur, ...page])
    } catch {
      setExhausted(true)
    } finally {
      setLoadingMore(false)
    }
  }
  // Default to the substantive answers. Browsing without a query, most rows are
  // one-line asides ("Let me check that") — they bury the conclusions this
  // screen exists to surface. A search is different: then the user asked for
  // those words, so nothing is filtered away.
  const notes = includeShort || query ? all : all.filter((n) => !n.fragment)
  const hidden = all.length - notes.length

  const mem = st.data?.memory
  return (
    <div className="grid gap-3">
      {/* What this screen is, in one paragraph (tester, 2026-10-12,
        * translated: "I don't understand why the Memory tab is needed"). The
        * name says where the words are kept; this says what you would come
        * here for. */}
      <p data-memory-intro className="max-w-[760px] text-[13px] leading-relaxed text-fg-muted">
        <span className="text-fg">Everything Claude wrote back to you, from every session, kept on this machine.</span>{' '}
        Search it when you remember a conclusion but not the session it was in — a name, an error, a decision — and open
        the moment it was written. With <span className="text-fg">Memory between sessions</span> on in Settings, a new
        session in a folder is also handed the last of what was written there, so it picks up where the previous one
        stopped.
      </p>
      <HandoffEffect holdout={mem?.holdout_pct} served={mem?.served} withheld={mem?.withheld} />
      <form
        className="flex items-center gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          setQuery(input.trim())
        }}
      >
        <input
          className="input max-w-[520px]"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="Search what Claude told you — a name, an error, a decision…"
          aria-label="Search Claude's answers"
        />
        <button
          type="submit"
          className="text-[12px] border border-accent/50 text-accent bg-accent/10 px-2 py-1 rounded-sm hover:bg-accent/20"
        >
          search
        </button>
        {query && (
          <button
            type="button"
            className="text-[11px] text-fg-muted hover:text-fg border border-border px-1.5 py-1 rounded-sm"
            onClick={() => { setInput(''); setQuery('') }}
          >
            clear
          </button>
        )}
        {hidden > 0 && (
          <button
            type="button"
            className="text-[11px] text-fg-muted hover:text-fg border border-border px-1.5 py-1 rounded-sm"
            onClick={() => setIncludeShort((v) => !v)}
          >
            {includeShort ? 'hide short remarks' : `+${hidden} short remarks`}
          </button>
        )}
        <span className="ml-auto text-[11px] text-fg-faint">
          {since ? `What Claude has told you, since ${since}. Local only.` : 'What Claude has told you. Local only.'}
        </span>
      </form>
      {/* A search over a history still moving in finds the newest of it alone. */}
      <MovingLine className="px-0.5" />

      {q.error && !q.data && <Empty title="Cannot search">{q.error.message}</Empty>}

      {!q.data && !q.error && <Skeleton rows={5} className="border border-border rounded-[var(--radius-panel)] bg-panel" />}

      {q.data && notes.length === 0 && (
        <Empty title={query ? `Nothing found for "${query}"` : 'No answers captured yet'}>
          {query
            ? 'Try a shorter phrase — this matches the words Claude wrote, not what you asked.'
            : 'Run a session and Claude’s written answers will be searchable here.'}
        </Empty>
      )}

      {notes.length > 0 && (
        <>
          <div className="text-[11px] text-fg-faint px-0.5">
            {notes.length} {notes.length === 1 ? 'answer' : 'answers'}
            {query ? ` matching "${query}"` : ' · most recent'} · subagent chatter excluded
          </div>
          <div className="grid gap-2">
            {notes.map((n) => (
              <NoteCard key={n.event_id} note={n} now={now} showSession />
            ))}
          </div>
          <div className="flex items-center gap-3 px-0.5">
            {!exhausted && (
              <button
                className="text-[11px] text-fg-muted hover:text-fg border border-border px-2 py-1 rounded-sm"
                onClick={() => void loadOlder()}
                disabled={loadingMore}
              >
                {loadingMore ? 'loading…' : 'load older answers'}
              </button>
            )}
            {exhausted && <span className="text-[11px] text-fg-faint">that is everything</span>}
          </div>
        </>
      )}
    </div>
  )
}
