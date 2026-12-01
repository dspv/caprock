/**
 * Conflicts (#/brain; ADR-063 amended 2026-12-01): two current decisions of
 * one project that cannot both hold, as the conflict check found them after
 * a read. Calm: nothing at all while none is open; otherwise one panel with
 * the count, each pair's one-line reason and its two memories, labelled A
 * (the older) and B. Keep A or Keep B supersedes the other memory; Dismiss
 * says it is no conflict, and the pair is never raised again. Until then an
 * agent that reads either memory through the MCP tools is told about both.
 * Resolving is the machine's; a paired device only reads.
 */
import { useCallback, useEffect, useState } from 'react'
import { api, errText, type BrainConflict, type BrainNode } from '@/lib/api'
import { useBrainFrames } from '@/lib/brain'
import { fmtAgo } from '@/lib/format'

/** The open conflicts, read again on every brain change. */
export function useBrainConflicts(): { conflicts: BrainConflict[]; open: number; reload: () => void } {
  const [v, setV] = useState<{ conflicts: BrainConflict[]; open: number }>({ conflicts: [], open: 0 })
  const reload = useCallback(() => {
    api.brainConflicts().then((r) => setV({ conflicts: r.conflicts ?? [], open: r.open ?? 0 }), () => {})
  }, [])
  useEffect(reload, [reload])
  useBrainFrames(() => reload())
  return { ...v, reload }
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

export function BrainConflicts({ owner, onSelect, now }: {
  owner: boolean
  onSelect: (id: number) => void
  now: number
}) {
  const { conflicts, open, reload } = useBrainConflicts()
  const [busy, setBusy] = useState(0)
  const [error, setError] = useState('')
  if (open === 0 || conflicts.length === 0) return null
  const act = async (id: number, fn: () => Promise<unknown>) => {
    setBusy(id)
    try {
      await fn()
      setError('')
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(0)
      reload()
    }
  }
  return (
    <section className="grid min-w-0 grid-cols-1 gap-2 rounded-[12px] border border-border bg-panel px-4 py-3.5" aria-labelledby="brain-conflicts-title" data-brain-conflicts>
      <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        <h2 id="brain-conflicts-title" className="text-[16px] font-semibold text-fg">Conflicts</h2>
        <span className="num rounded-full bg-panel-2 px-1.5 text-[12px] text-fg-muted" data-brain-conflicts-count>{open}</span>
      </div>
      <p className="text-[12.5px] leading-snug text-fg-muted">
        Two current decisions that say different things. Agents that read either one are told about both until you keep one.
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
            {owner && (
              <button type="button" disabled={busy === c.id} onClick={() => void act(c.id, () => api.dismissBrainConflict(c.id))} data-brain-conflict-dismiss
                title="Not a conflict: both hold. This pair is never raised again."
                className="justify-self-end text-[12px] text-fg-muted hover:text-fg disabled:opacity-50">
                Dismiss
              </button>
            )}
          </li>
        ))}
      </ul>
      {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
    </section>
  )
}
