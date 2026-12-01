/**
 * Conflicts (#/brain; ADR-063 amended 2026-12-01): two current decisions of
 * one project that cannot both hold, as a conflict check found them — after
 * a read, or when an old decision was used. Calm: nothing at all while none
 * is open; otherwise one panel with the count and at most two conflicts, the
 * oldest used first (the rest wait their turn), each with its one-line
 * reason and its two memories, labelled A (the older) and B. Keep A or Keep
 * B supersedes the other memory; Write a new rule opens an editor with a
 * draft that merges both — written by the reader 2nd Brain reads with,
 * within its daily limit — to save in one click or edit first, and the rule
 * replaces both; without a draft the editor opens empty with both decisions
 * quoted, never a wait. Dismiss says it is no conflict, and the pair is
 * never raised again. Until then an agent that reads either memory through
 * the MCP tools is told about both. Resolving is the machine's; a paired
 * device only reads.
 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errText, type BrainConflict, type BrainNode, type BrainRuleDraft } from '@/lib/api'
import { useBrainFrames } from '@/lib/brain'
import { fmtAgo } from '@/lib/format'

/** The open conflicts in turn, read again on every brain change. */
export function useBrainConflicts(): { conflicts: BrainConflict[]; open: number; reload: () => void } {
  const [v, setV] = useState<{ conflicts: BrainConflict[]; open: number }>({ conflicts: [], open: 0 })
  const reload = useCallback(() => {
    api.brainConflictsTurn().then((r) => setV({ conflicts: r.conflicts ?? [], open: r.open ?? 0 }), () => {})
  }, [])
  useEffect(reload, [reload])
  useBrainFrames(() => reload())
  return { ...v, reload }
}

/** Why there is no draft, said once above the empty editor. */
export const RULE_WHY: Record<NonNullable<BrainRuleDraft['why']>, string> = {
  off: 'Reading is off, so no draft was written.',
  no_reader: 'No coding agent to write a draft with.',
  limit: 'Today’s limit is reached, so no draft was written.',
  failed: 'The draft could not be written.',
}

function Side({ label, node, onSelect, onKeep, busy }: {
  label: 'A' | 'B'
  node: BrainNode
  onSelect: (id: number) => void
  onKeep?: () => void
  busy: boolean
}) {
  return (
    <div className="flex min-w-0 items-baseline gap-2">
      <span className="num w-[14px] shrink-0 text-[12px] font-semibold text-fg-muted" aria-hidden>{label}</span>
      <button type="button" onClick={() => onSelect(node.id)} title={node.summary || node.title}
        className="min-w-0 flex-1 truncate text-left text-[13px] text-fg hover:text-accent" data-brain-conflict-side={label}>
        {node.title}
      </button>
      {onKeep && (
        <button type="button" disabled={busy} onClick={onKeep} data-brain-conflict-keep={label}
          title={`Keep ${label}: the other one is marked replaced`}
          className="shrink-0 rounded-[6px] border border-border px-2 py-0.5 text-[12px] text-fg-muted hover:border-border-strong hover:text-fg disabled:opacity-50">
          Keep {label}
        </button>
      )}
    </div>
  )
}

function Quote({ label, node }: { label: 'A' | 'B'; node: BrainNode }) {
  return (
    <blockquote className="min-w-0 border-l-2 border-border pl-2 text-[12.5px] leading-snug text-fg-muted [overflow-wrap:anywhere]" data-brain-rule-quote={label}>
      <span className="font-semibold">{label}</span> {node.title}{node.summary && node.summary !== node.title ? ` — ${node.summary}` : ''}
    </blockquote>
  )
}

type RuleState = 'drafting' | 'drafted' | 'empty'

/**
 * The editor of a new rule: open at once, the draft filled in when it
 * arrives unless the user has started typing; Save rule saves what is in
 * the fields.
 */
export function RuleEditor({ conflict, onSave, onCancel, busy }: {
  conflict: BrainConflict
  onSave: (title: string, summary: string) => void
  onCancel: () => void
  busy: boolean
}) {
  const [state, setState] = useState<RuleState>('drafting')
  const [why, setWhy] = useState<BrainRuleDraft['why']>()
  const [title, setTitle] = useState('')
  const [summary, setSummary] = useState('')
  const touched = useRef(false)
  useEffect(() => {
    let live = true
    api.draftBrainRule(conflict.id).then(
      (r) => {
        if (!live) return
        const d = r.draft
        if (d?.drafted && d.title) {
          if (!touched.current) {
            setTitle(d.title)
            setSummary(d.summary ?? '')
          }
          setState('drafted')
        } else {
          setWhy(d?.why ?? 'failed')
          setState('empty')
        }
      },
      () => {
        if (!live) return
        setWhy('failed')
        setState('empty')
      },
    )
    return () => { live = false }
  }, [conflict.id])
  const edit = (set: (v: string) => void) => (e: { target: { value: string } }) => {
    touched.current = true
    set(e.target.value)
  }
  const field = 'w-full min-w-0 rounded-[6px] border border-border bg-panel px-2 py-1 text-[13px] text-fg focus:border-accent focus:outline-none'
  return (
    <form className="grid min-w-0 grid-cols-1 gap-1.5 rounded-[8px] border border-border bg-panel px-2.5 py-2" data-brain-rule-editor data-brain-rule-state={state}
      aria-label="New rule" onSubmit={(e) => { e.preventDefault(); if (title.trim()) onSave(title.trim(), summary.trim()) }}>
      {state === 'drafting' && <p className="text-[12px] text-fg-muted" data-brain-rule-note>Writing a draft that merges both…</p>}
      {state === 'empty' && (
        <>
          <p className="text-[12px] text-fg-muted" data-brain-rule-note>{RULE_WHY[why ?? 'failed']} Write the rule yourself:</p>
          <Quote label="A" node={conflict.a} />
          <Quote label="B" node={conflict.b} />
        </>
      )}
      <input className={field} aria-label="Rule" placeholder="The rule, in one line" value={title} onChange={edit(setTitle)} maxLength={200} data-brain-rule-title />
      <textarea className={`${field} min-h-[52px] resize-y`} aria-label="Why" placeholder="Why (optional)" value={summary} onChange={edit(setSummary)}
        rows={2} maxLength={1000} data-brain-rule-summary />
      <div className="flex flex-wrap items-center justify-end gap-2">
        <button type="button" onClick={onCancel} className="text-[12px] text-fg-muted hover:text-fg">Cancel</button>
        <button type="submit" disabled={busy || !title.trim()} data-brain-rule-save
          title="Save the rule: it replaces both decisions"
          className="rounded-[6px] bg-accent px-2.5 py-0.5 text-[12px] font-medium text-panel hover:bg-accent-strong disabled:opacity-50">
          Save rule
        </button>
      </div>
    </form>
  )
}

export function BrainConflicts({ owner, onSelect, now }: {
  owner: boolean
  onSelect: (id: number) => void
  now: number
}) {
  const { conflicts, open, reload } = useBrainConflicts()
  const [busy, setBusy] = useState(0)
  const [writing, setWriting] = useState(0)
  const [error, setError] = useState('')
  if (open === 0 || conflicts.length === 0) return null
  const act = async (id: number, fn: () => Promise<unknown>) => {
    setBusy(id)
    try {
      await fn()
      setError('')
      setWriting(0)
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(0)
      reload()
    }
  }
  const waiting = open - conflicts.length
  return (
    <section className="grid min-w-0 grid-cols-1 gap-2 rounded-[12px] border border-border bg-panel px-4 py-3.5" aria-labelledby="brain-conflicts-title" data-brain-conflicts>
      <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        <h2 id="brain-conflicts-title" className="text-[16px] font-semibold text-fg">Conflicts</h2>
        <span className="num rounded-full bg-panel-2 px-1.5 text-[12px] text-fg-muted" data-brain-conflicts-count>{open}</span>
      </div>
      <p className="text-[12.5px] leading-snug text-fg-muted">
        Two current decisions that say different things. Agents that read either one are told about both until you settle it.
      </p>
      <ul className="grid min-w-0 grid-cols-1 gap-1.5" aria-label="Conflicts">
        {conflicts.map((c) => (
          <li key={c.id} className="grid min-w-0 grid-cols-1 gap-1 rounded-[8px] bg-panel-2/60 px-3 py-2" data-brain-conflict={c.id}>
            <p className="flex min-w-0 items-baseline gap-1.5 text-[12.5px] text-fg-muted">
              <span aria-hidden className="inline-block h-[7px] w-[7px] shrink-0 translate-y-[-1px] rounded-full bg-[var(--color-warn)]" />
              <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{c.reason}</span>
              <span className="shrink-0 text-[11.5px]">{[c.a.source.project, fmtAgo(c.found_at, now)].filter(Boolean).join(' · ')}</span>
            </p>
            <Side label="A" node={c.a} onSelect={onSelect} busy={busy === c.id}
              onKeep={owner ? () => void act(c.id, () => api.keepBrainConflict(c.id, c.a.id)) : undefined} />
            <Side label="B" node={c.b} onSelect={onSelect} busy={busy === c.id}
              onKeep={owner ? () => void act(c.id, () => api.keepBrainConflict(c.id, c.b.id)) : undefined} />
            {owner && writing === c.id && (
              <RuleEditor conflict={c} busy={busy === c.id} onCancel={() => setWriting(0)}
                onSave={(title, summary) => void act(c.id, () => api.ruleBrainConflict(c.id, title, summary))} />
            )}
            {owner && writing !== c.id && (
              <div className="flex flex-wrap items-center justify-end gap-3">
                <button type="button" disabled={busy === c.id} onClick={() => { setError(''); setWriting(c.id) }} data-brain-conflict-rule
                  title="Write one rule that settles it; it replaces both"
                  className="rounded-[6px] border border-border px-2 py-0.5 text-[12px] text-fg-muted hover:border-border-strong hover:text-fg disabled:opacity-50">
                  Write a new rule
                </button>
                <button type="button" disabled={busy === c.id} onClick={() => void act(c.id, () => api.dismissBrainConflict(c.id))} data-brain-conflict-dismiss
                  title="Not a conflict: both hold. This pair is never raised again."
                  className="text-[12px] text-fg-muted hover:text-fg disabled:opacity-50">
                  Dismiss
                </button>
              </div>
            )}
          </li>
        ))}
      </ul>
      {waiting > 0 && (
        <p className="text-[12px] text-fg-muted" data-brain-conflicts-waiting>
          {waiting === 1 ? '1 more waits its turn.' : `${waiting} more wait their turn.`}
        </p>
      )}
      {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
    </section>
  )
}
