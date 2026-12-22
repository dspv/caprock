/**
 * An agent session that ended and nobody asked it to (owner, 2026-11-20,
 * translated: a Claude Code session Caprock started died when he quit
 * Chrome, its tab silently became a shell, and the session was nowhere to
 * be found, not even in Recently closed).
 *
 * The daemon decides (agents.Unexpected, GET /v1/agents/{id}/exit
 * `unexpected`): a non-zero exit or a signal, not a Stop, a closed tab, a
 * freed session or a restart from Caprock, and not an exit at once (that one
 * has its own panel, components/EarlyExit.tsx). A clean `/exit` is the
 * user's own and says nothing — except within minutes of a move to another
 * subscription (lib/continueOn.ts arrivedByMove), which the line then says.
 *
 * Its tab closes, and the session goes on Recently closed with *ended
 * unexpectedly* and Resume (owner, 2026-12-22, translated: sessions whose
 * Claude had ended were still listed under Open three days later, each tab
 * an empty shell). Until then the tab fell back to a shell that kept the
 * session's name and a line at its top (components/EndedNotice.tsx) with
 * Resume and a ×; such a shell nobody has used since closes too
 * (`unusedEndedShells`). The line is still what a clean exit just after a
 * move to another subscription shows (`moved`). What the line says is kept
 * on the shell's tab target (`TabTarget.ended`), so it survives a reload
 * and a restart of the background service.
 */
import type { AgentExit, SessionSummary } from './api'
import type { PaneLeaf, PaneNode, Tab } from './tabs'

export interface EndedAgent {
  /** The agent session that ended; Resume continues it under this id. */
  sessionId: string
  /** Its name or title when it ended: the tab keeps it. */
  title: string
  /** Its exit code; -1 when a signal killed it. */
  code: number
  /** When it ended, unix ms. */
  at: number
  /** The folder it ran in, where Resume starts it. */
  cwd?: string
  /** It closed cleanly just after a move to another subscription (issue #1405). */
  moved?: boolean
  /** The × was pressed: the line is gone, the tab keeps the name. */
  dismissed?: boolean
}

/** The report says nobody asked it to end. */
export function endedUnexpectedly(rep: AgentExit | null | undefined): boolean {
  return !!rep && rep.unexpected === true && !rep.early
}

/** Why it ended, in words: a signal (code -1, as the OS reports it) or the code. */
export function endCause(code: number): string {
  return code < 0 ? 'killed by a signal' : `exited with code ${code}`
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

/** "19:58" today; "18 Nov 19:58" on another day. Local time. */
export function endedClock(at: number, now = Date.now()): string {
  const d = new Date(at)
  const hm = `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  const n = new Date(now)
  const today = d.getFullYear() === n.getFullYear() && d.getMonth() === n.getMonth() && d.getDate() === n.getDate()
  return today ? hm : `${d.getDate()} ${MONTHS[d.getMonth()]} ${hm}`
}

/** The notice's line: "ops ended unexpectedly at 19:58 (killed by a signal)", or "ops closed at 01:52, just after it moved to another subscription". */
export function endedText(e: EndedAgent, now = Date.now()): string {
  if (e.moved) return `${e.title || 'The session'} closed at ${endedClock(e.at, now)}, just after it moved to another subscription`
  return `${e.title || 'The session'} ended unexpectedly at ${endedClock(e.at, now)} (${endCause(e.code)})`
}

/** A stored value, checked: anything malformed is not trusted. */
export function validEnded(x: unknown): x is EndedAgent {
  const e = x as EndedAgent
  return !!e && typeof e === 'object' && typeof e.sessionId === 'string' && e.sessionId !== '' &&
    typeof e.title === 'string' && typeof e.code === 'number' && typeof e.at === 'number'
}

/**
 * The shells left in an agent's place by an end nobody asked for, before
 * such a tab closed instead (owner, 2026-12-22), that nobody has used since:
 * the line on top neither dismissed (its × keeps the shell) nor answered, and
 * no program running in it. Their tabs close; the session is already on
 * Recently closed. A move's line (`moved`) is left: that exit was the user's
 * own. A shell the list does not carry yet is left too, rather than closed
 * on a list that has not loaded. Pure; in tab order, each once.
 */
export function unusedEndedShells(tabs: readonly Tab[], sessions: ReadonlyMap<string, Pick<SessionSummary, 'status' | 'program'>>): string[] {
  const out: string[] = []
  for (const t of tabs) {
    for (const l of panes(t.root)) {
      const e = l.target.kind === 'shell' ? l.target.ended : undefined
      if (!e || e.moved || e.dismissed) continue
      const s = sessions.get(l.target.sessionId)
      if (!s || s.status === 'ended' || s.program || out.includes(l.target.sessionId)) continue
      out.push(l.target.sessionId)
    }
  }
  return out
}

// tabs.ts imports this file, so its leaves() is not imported back.
function panes(n: PaneNode): PaneLeaf[] {
  return n.type === 'pane' ? [n] : n.children.flatMap(panes)
}

/** The toast for a tab closed because its agent ended unexpectedly. */
export function endedClosedToast(e: EndedAgent, now = Date.now()): string {
  return `${endedText(e, now)}, so its tab closed. Resume it from Recently closed.`
}
