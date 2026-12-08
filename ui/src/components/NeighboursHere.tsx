/**
 * The other live sessions in this session's checkout, on any subscription or
 * agent (ADR-123), as a small pill on the inspector's name row: *2 here ▾*,
 * right after the folder and branch, drawn only when there is one (owner,
 * 2026-12-08, translated: the "Sessions here" line under the name "spoils
 * the whole look"; variant A+). It never wraps and gives way to nothing: the
 * name ellipsizes first, the state and mode keep the right edge.
 *
 * A click opens a short list under it (lib/useAnchoredMenu, as the
 * subscription's ▾ does), each row one CSS grid of two lines so every row's
 * edges and the state column line up (owner, 2026-12-08: the mockup was
 * crooked):
 *
 * - **Line 1** — the subscription's colour dot (the sidebar stripe's), the
 *   session's name, and flush right its state and how long: *working*,
 *   *waiting*, *idle 4m*, *done 3h*.
 * - **Line 2**, under the name — what it does and its branch, *Running tests
 *   · fix/retry*; or, when it edited the files this session edited in the
 *   last half hour, the warning instead: *⚠ also edits api/checkout.go +1*
 *   (`GET /v1/overlap`, read already by the cockpit's checkout chip).
 *
 * A row brings that session's tab forward (a terminal for Caprock's own,
 * read-only otherwise, rule 7); its title says the agent and its sign-in,
 * branch, what it is working on and the files it edited lately. The daemon
 * decides the checkout (lib/neighbours).
 */
import { useContext } from 'react'
import { createPortal } from 'react-dom'
import type { Neighbour, SessionSummary } from '@/lib/api'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { hereLabel, hereRow, mayHaveNeighbours, useNeighbours, type HereRow, type HereTone } from '@/lib/neighbours'
import { relPath, useOverlap } from '@/lib/overlap'
import { openSession } from '@/lib/sessionJump'
import { subColorOf, type SubColor } from '@/lib/subcolor'
import { useAnchoredMenu } from '@/lib/useAnchoredMenu'
import { useSubscriptionList } from './SubscriptionPicker'
import { SubDot, useSubColorsOf } from './SubColor'
import { ChevronIcon } from './AppIcons'

const MENU_W = 300

const TONE: Record<HereTone, string> = { ok: 'text-ok', warn: 'text-warn', faint: 'text-fg-faint' }

export function NeighboursHere({ s }: { s: SessionSummary }) {
  const host = useContext(PipelineHostContext)
  const gate = mayHaveNeighbours(s, host.sessions)
  const v = useNeighbours(s.session_id, gate, true)
  const list = v?.on ? v.neighbours : []
  // The files both edited, from the read the cockpit's checkout chip already shares.
  const overlap = useOverlap(list.length > 0)
  const { open, setOpen, close, place, button, menu, onKey } = useAnchoredMenu(MENU_W)
  // The sidebar's stripe colours, asked only while the list is open.
  const colors = useSubColorsOf(useSubscriptionList(open).all)
  if (list.length === 0) return null
  const entry = overlap.sessions[s.session_id]
  const sharedWith = (id: string) => {
    const p = entry?.with.find((w) => w.session_id === id)
    return p ? p.files.map((f) => relPath(f, entry!.checkout)) : []
  }
  const now = Date.now()
  const rows = list.map((n) => ({ n, row: hereRow(n, host.sessions?.find((o) => o.session_id === n.session_id), sharedWith(n.session_id), now) }))
  const warns = rows.some((r) => r.row.shared.length > 0)
  const go = (n: Neighbour) => {
    close(false)
    openSession(host.onOpenSession, n.session_id, n.started_by_caprock)
  }
  return (
    <>
      <button
        ref={button}
        type="button"
        data-neighbours={list.length}
        data-neighbours-warn={warns || undefined}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={`${list.length} other ${list.length === 1 ? 'session' : 'sessions'} in this folder`}
        title="Other agent sessions working in this repository now, on any subscription. Each is told about the others at its hooks and can message them through Caprock."
        onClick={() => setOpen((o) => !o)}
        onKeyDown={(e) => { if (e.key === 'Escape' && open) { e.preventDefault(); e.stopPropagation(); close(true) } }}
        className="inline-flex shrink-0 items-center gap-0.5 whitespace-nowrap rounded-full border border-[var(--app-hairline)] px-2 text-[12px] leading-[18px] text-accent outline-none hover:bg-[var(--app-row-hover)] focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] aria-expanded:bg-[var(--app-row-hover)]"
      >
        {warns && <span aria-hidden className="text-warn">⚠ </span>}
        {hereLabel(list.length)}
        <span aria-hidden className="inline-flex rotate-90 text-accent"><ChevronIcon size={10} /></span>
      </button>
      {open && createPortal(
        <div ref={menu} role="menu" aria-label="Sessions in this folder" data-neighbours-menu onKeyDown={onKey} style={place ?? { position: 'fixed', visibility: 'hidden' }}
          className="z-30 grid rounded-[8px] border border-border-strong bg-panel p-1 shadow-lg">
          <p className="px-2 pb-0.5 pt-1 text-[11px] text-fg-faint">Also working in this folder</p>
          {rows.map(({ n, row }) => <Row key={n.session_id} n={n} row={row} sub={subColorOf(colors, n.agent, n.subscription)} onGo={go} />)}
        </div>,
        document.body,
      )}
    </>
  )
}

function Row({ n, row, sub, onGo }: { n: Neighbour; row: HereRow; sub?: SubColor; onGo: (n: Neighbour) => void }) {
  const line2 = row.warn || row.sub
  return (
    <button
      type="button"
      role="menuitem"
      data-neighbour={n.session_id}
      title={row.title}
      onClick={() => onGo(n)}
      className="grid min-w-0 grid-cols-[7px_minmax(0,1fr)_auto] items-center gap-x-2 gap-y-px rounded-[5px] px-2 py-[5px] text-left outline-none hover:bg-[var(--app-row-hover)] focus-visible:bg-[var(--app-row-hover)] focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]"
    >
      {sub ? <SubDot sub={sub} /> : <span aria-hidden className="h-[7px] w-[7px] rounded-full bg-[var(--app-hairline)]" />}
      <span data-neighbour-name className="min-w-0 truncate text-[12.5px] font-medium leading-[18px] text-fg">{row.name}</span>
      <span data-neighbour-state className={`whitespace-nowrap text-right text-[11.5px] leading-[18px] tabular-nums ${TONE[row.tone]}`}>{row.state}</span>
      {line2 && (
        <span data-neighbour-sub={row.warn ? 'warn' : 'doing'}
          className={`col-span-2 col-start-2 min-w-0 truncate text-[11px] leading-[15px] ${row.warn ? 'text-warn' : 'text-fg-faint'}`}>
          {line2}
        </span>
      )}
    </button>
  )
}
