/**
 * The team rules this session was given at its start (issue #1195), so "why
 * did the agent do that" has an answer. Folded to one line; nothing at all on
 * a computer in no team, or for a session that was given none. The record is
 * this computer's own and is sent nowhere.
 */
import { useState } from 'react'
import { api } from '@/lib/api'
import { useEnrolledSeen } from '@/lib/teamsSeen'
import { useApi } from '@/lib/useApi'

export function TeamRulesGiven({ sessionId }: { sessionId: string }) {
  return useEnrolledSeen() ? <Given sessionId={sessionId} /> : null
}

function Given({ sessionId }: { sessionId: string }) {
  const { data } = useApi(() => api.teamGiven(sessionId), [sessionId], { live: false })
  const [open, setOpen] = useState(false)
  if (!data?.rules.length) return null
  const n = data.rules.length
  return (
    <section aria-label="Team rules" data-team-rules-given className="grid gap-1.5 text-[12px]">
      <button type="button" aria-expanded={open} onClick={() => setOpen((o) => !o)} className="text-left text-fg-muted hover:text-fg">
        {open ? '▾' : '▸'} Started with {n} team rule{n === 1 ? '' : 's'} from {data.team}
      </button>
      {open && (
        <ul className="grid gap-2 pl-3 [overflow-wrap:anywhere]">
          {data.rules.map((r, i) => (
            <li key={i}>
              <p className="font-medium text-fg">{r.title}</p>
              {r.text && r.text !== r.title && <p className="whitespace-pre-wrap text-fg-muted">{r.text}</p>}
              {r.state !== 'same' && <p className="text-fg-faint">{r.state === 'changed' ? 'Edited since: this session was told an earlier version.' : 'Deleted since.'}</p>}
            </li>
          ))}
          {data.left > 0 && <li className="text-fg-faint">{data.left} more did not fit; the agent was told how to list them.</li>}
        </ul>
      )}
    </section>
  )
}
