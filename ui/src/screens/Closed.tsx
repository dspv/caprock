/**
 * Closed tabs (`#/closed`): every agent tab closed in the app that is still
 * kept (lib/recentlyClosed.ts, the newest RECENTLY_CLOSED_MAX), newest first,
 * each named as its tab was, with its project and when it closed. The
 * sidebar's *Recently closed* shows five; its *Show all closed tabs* opens
 * this page (owner, 2026-12-16, translated: "Show all in History takes me to
 * some page — the Lifetime cost page — and I'm like, where is it?").
 *
 * A row brings the conversation back as its sidebar row does (the app's
 * `onReopenClosed`, through PipelineHostContext); in a browser, which has no
 * tabs, it opens the session's page, which has *Continue here*.
 */
import { useContext, useEffect, useState } from 'react'
import { MachineTag } from '@/components/MachineTag'
import { closedAgo, closedName, closedProject, loadRecentlyClosed, RECENTLY_CLOSED_EVENT, type ClosedTab } from '@/lib/recentlyClosed'
import { endedClock } from '@/lib/endedAgent'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { href } from '@/lib/router'
import { useNow } from '@/lib/useNow'

/** Where a row goes without the app: the session's page, here or on its computer. */
function pageOf(e: ClosedTab): string {
  if (e.machine && e.remote) return href({ name: 'machine', id: e.machine, session: e.remote })
  return href({ name: 'session', id: e.sessionId })
}

export function ClosedScreen() {
  const host = useContext(PipelineHostContext)
  const [list, setList] = useState<ClosedTab[]>(() => loadRecentlyClosed())
  useEffect(() => {
    const reload = () => setList(loadRecentlyClosed())
    reload()
    window.addEventListener(RECENTLY_CLOSED_EVENT, reload)
    return () => window.removeEventListener(RECENTLY_CLOSED_EVENT, reload)
  }, [])
  const now = useNow(30_000)
  return (
    <div data-closed-page className="mx-auto grid w-full max-w-[760px] gap-3">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <h1 className="text-[20px] font-semibold tracking-tight">
          Closed tabs
          {list.length > 0 && <span className="ml-2 align-middle text-[14px] font-normal text-fg-faint num" aria-label={`${list.length} closed tabs`}>{list.length}</span>}
        </h1>
      </div>
      <p className="text-[13px] text-fg-muted">
        The agent tabs you closed in this app, newest first. Click one to bring its conversation back in a tab. Sessions that timers, scripts and other tools ran on their own are not listed.
      </p>
      {list.length === 0 ? (
        <div className="rounded-[12px] border border-border bg-panel px-4 py-8 text-center text-[14px] text-fg-muted">No closed tabs yet.</div>
      ) : (
        <ul aria-label="Closed tabs" className="overflow-hidden rounded-[12px] border border-border bg-panel">
          {list.map((e) => {
            const name = closedName(e, now)
            const where = closedProject(e)
            const body = (
              <>
                <span className="flex w-full min-w-0 items-center gap-2">
                  <span data-closed-page-title className="min-w-0 flex-1 truncate text-[14px] text-fg">{name}</span>
                  {e.machine && <MachineTag name={e.machineName || 'another computer'} />}
                  <span className="mono shrink-0 text-[12px] text-fg-faint" title={new Date(e.closedAt).toLocaleString()}>{endedClock(e.closedAt, now)}</span>
                </span>
                <span className="w-full min-w-0 truncate text-[12.5px] text-fg-faint">
                  {e.unexpected ? <span className="text-warn">ended unexpectedly</span> : closedAgo(e.closedAt, now) === 'now' ? 'closed just now' : `closed ${closedAgo(e.closedAt, now)} ago`}
                  {where ? ` · ${where}` : ''}
                </span>
              </>
            )
            const cls = 'flex w-full min-w-0 flex-col items-start gap-0.5 px-3 py-2 text-left hover:bg-[var(--app-row-hover)]'
            return (
              <li key={e.sessionId} className="border-b border-border last:border-b-0">
                {host.onReopenClosed ? (
                  <button type="button" data-closed-page-row={e.sessionId} title={`Reopen ${name} in a tab`} onClick={() => host.onReopenClosed!(e)} className={cls}>{body}</button>
                ) : (
                  <a data-closed-page-row={e.sessionId} href={pageOf(e)} className={cls}>{body}</a>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
