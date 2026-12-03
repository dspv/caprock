/**
 * The inspector's Neighbours line (ADR-123): the other live sessions in this
 * session's checkout, on any subscription or agent — *Sessions here:* and
 * each by name, a click away from its tab; its agent, sign-in and what it
 * does are in its tooltip (owner, 2026-12-03, translated: "it should close
 * with a cross or dismiss, and can be shorter: sessions here and a list,
 * without the subscription"). The × closes it until another session joins,
 * remembered in this browser. Drawn only when there is one; the daemon
 * decides the checkout (lib/neighbours).
 */
import { useContext, useState } from 'react'
import type { SessionSummary } from '@/lib/api'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { mayHaveNeighbours, neighboursLabel, readDismissed, stillDismissed, useNeighbours, writeDismissed } from '@/lib/neighbours'
import { openSession } from '@/lib/sessionJump'

export function NeighboursLine({ s }: { s: SessionSummary }) {
  const host = useContext(PipelineHostContext)
  const gate = mayHaveNeighbours(s, host.sessions)
  const v = useNeighbours(s.session_id, gate, true)
  const [closed, setClosed] = useState<{ sid: string; ids: string[] }>(() => ({ sid: s.session_id, ids: readDismissed(s.session_id) }))
  const dismissed = closed.sid === s.session_id ? closed.ids : readDismissed(s.session_id)
  const list = v?.on ? v.neighbours : []
  const ids = list.map((n) => n.session_id)
  if (list.length === 0 || stillDismissed(ids, dismissed)) return null
  const close = () => {
    writeDismissed(s.session_id, ids)
    setClosed({ sid: s.session_id, ids })
  }
  return (
    <div data-neighbours={list.length} className="flex min-w-0 items-start gap-1 text-[12px] text-fg-muted">
      <p className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-[2px]"
        title="Other agent sessions working in this repository now, on any subscription. Each is told about the others at its hooks and can message them through Caprock.">
        <span className="whitespace-pre text-fg-faint">{neighboursLabel()}: </span>
        {list.map((n, i) => (
          <span key={n.session_id} className="inline-flex min-w-0 max-w-full items-baseline">
            <button
              type="button"
              data-neighbour={n.session_id}
              onClick={() => openSession(host.onOpenSession, n.session_id, n.started_by_caprock)}
              title={`${n.name} · ${n.agent_label} on ${n.subscription_label}${n.branch ? ` · ${n.branch}` : ''}${n.doing ? `\nWorking on: ${n.doing}` : ''}${n.files.length ? `\nEdited lately: ${n.files.slice(0, 5).join(', ')}` : ''}`}
              className="min-w-0 truncate text-accent underline-offset-2 hover:underline"
            >
              {n.name}
            </button>
            {i < list.length - 1 && <span className="shrink-0 whitespace-pre text-fg-faint">, </span>}
          </span>
        ))}
      </p>
      <button type="button" data-neighbours-close aria-label="Hide sessions here until another one joins" title="Hide until another session joins"
        onClick={close}
        className="-mr-1 shrink-0 rounded-[4px] px-1 leading-[16px] text-fg-faint outline-none hover:bg-[var(--app-row-hover)] hover:text-fg focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]">
        ×
      </button>
    </div>
  )
}
