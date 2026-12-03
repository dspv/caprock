/**
 * A tab whose session ended somewhere else (owner, 2026-12-03, translated:
 * "When I end a session on the phone, on the computer it still hangs in the
 * open tabs, and when you open it there is a connection error, which is
 * misleading").
 *
 * A terminal tab out of sight lets its socket go after 30 s
 * (TerminalPane HIDDEN_DISCONNECT_MS), so it never heard the exit, and the
 * tab went on looking live; opened, it reconnected to a process that was
 * gone and showed the daemon's refusal as a connection error until it gave
 * up. The workspace now watches the session list instead: a terminal pane
 * whose session the list says has ended is settled as its exit would have
 * been, from how it ended (GET /v1/agents/{id}/exit):
 *
 * - **close** — somebody ended it on purpose (`stopped`: End on a phone, in
 *   another window, a Home row's End). The tab closes, as the tab of the
 *   window that ended it does, goes on Recently closed, and a toast says the
 *   conversation is saved.
 * - **unexpected** — nobody asked (ADR-100): the shell with its *ended
 *   unexpectedly* line and Resume, as when the tab saw it happen.
 * - **observe** — anything else (a clean `/exit`, a report from before a
 *   restart of the background service, which does not keep `stopped`): its
 *   conversation, read-only, with Continue here, as a pane whose process is
 *   gone shows (AppShell onPaneGone).
 * - **wait** — no report: the session runs again under its id (a resume
 *   just started, the list not caught up yet), so nothing is done.
 *
 * Pure.
 */
import type { AgentExit, SessionSummary } from './api'
import { leaves, type Tab } from './tabs'

export type EndedTabAction = 'close' | 'unexpected' | 'observe' | 'wait'

/** What to do with a tab whose session ended out of its sight. */
export function endedTabAction(rep: AgentExit | null | undefined): EndedTabAction {
  if (!rep) return 'wait'
  if (rep.stopped) return 'close'
  if (rep.unexpected && !rep.early) return 'unexpected'
  return 'observe'
}

/**
 * The sessions a terminal pane shows (a `session` or `shell` target) that the
 * list says have ended — once each, in tab order. One continued elsewhere at
 * its limit is left to that move (ADR-090), which gives the tab the new one.
 */
export function endedTabSessions(tabs: readonly Tab[], sessions: ReadonlyMap<string, Pick<SessionSummary, 'status' | 'limit_hit'>>): string[] {
  const out: string[] = []
  for (const t of tabs) {
    for (const l of leaves(t.root)) {
      if (l.target.kind !== 'session' && l.target.kind !== 'shell') continue
      const id = l.target.sessionId
      const s = sessions.get(id)
      if (!s || s.status !== 'ended' || s.limit_hit || out.includes(id)) continue
      out.push(id)
    }
  }
  return out
}

/** The toast for a tab closed because its session was ended elsewhere. */
export function endedElsewhereToast(title: string): string {
  return `“${title}” was ended, so its tab closed. The conversation is saved — reopen it from History or the sidebar.`
}
