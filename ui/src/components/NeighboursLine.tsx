/**
 * The inspector's Neighbours line (ADR-123): the other live sessions in this
 * session's checkout, on any subscription or agent — how many, and each by
 * name with its sign-in, a click away from its tab. Drawn only when there is
 * one; the daemon decides the checkout (lib/neighbours).
 */
import { useContext } from 'react'
import type { SessionSummary } from '@/lib/api'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { mayHaveNeighbours, neighboursLabel, useNeighbours } from '@/lib/neighbours'
import { openSession } from '@/lib/sessionJump'

export function NeighboursLine({ s }: { s: SessionSummary }) {
  const host = useContext(PipelineHostContext)
  const gate = mayHaveNeighbours(s, host.sessions)
  const v = useNeighbours(s.session_id, gate, true)
  const list = v?.on ? v.neighbours : []
  if (list.length === 0) return null
  return (
    <p data-neighbours={list.length} className="flex min-w-0 flex-wrap items-baseline gap-x-1 text-[12px] text-fg-muted"
      title="Other agent sessions working in this repository now, on any subscription. Each is told about the others at its hooks and can message them through Caprock.">
      <span className="text-fg-faint">{neighboursLabel(v)}:</span>{' '}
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
          <span className="shrink-0 whitespace-nowrap text-fg-faint">&nbsp;· {n.subscription_label}{i < list.length - 1 ? ',' : ''}</span>{i < list.length - 1 ? ' ' : ''}
        </span>
      ))}
    </p>
  )
}
