/**
 * Runs a script started (owner, 2026-12-12): a `codex exec` or `claude -p`
 * run that a program started, not a person (`SessionSummary.script_run`). A
 * translation script that starts one per language filled *Running, no tab*
 * with seven identical rows; the owner could not tell what to do with them.
 * While they run, a project's are one folded row, *7 background runs ·
 * caprock-web*, that a click opens to the rows; each leaves the list when it
 * ends (the daemon ends a `codex exec` run on its task_complete), and stays
 * in History and search.
 *
 * Pure: the screen reads it, nothing is sent to any session (rule 7).
 */
import type { SessionNode } from './sidebar'

/** From this many of a project's runs up, they fold into one row; one alone stays a row. */
export const SCRIPT_RUNS_FOLD_FROM = 2

/** The part of a sidebar row the grouping reads (components/ProjectRow.tsx SidebarRow). */
export interface ScriptRunRow {
  tab?: unknown
  node?: SessionNode
  projectId: string
  projectName?: string
}

/** One entry of a list: a row as it was, or a project's runs folded into one. */
export type RunsEntry<R> =
  | { kind: 'row'; row: R }
  | { kind: 'runs'; projectId: string; projectName?: string; rows: R[]; working: number }

/**
 * Whether a row is a run a script started that may fold: no tab (a tab is
 * the user's own), not a shell, and asking nothing — a row that waits on you
 * is never folded away.
 */
export function isScriptRunRow(r: ScriptRunRow): boolean {
  const x = r.node
  return !r.tab && !!x && !x.isShell && !!x.session.script_run && x.session.status !== 'ended' && !x.asks && !x.waiting
}

/**
 * The rows with each project's runs a script started folded into one entry,
 * placed where its first run was; the other rows keep their order. A
 * project with fewer than SCRIPT_RUNS_FOLD_FROM runs keeps them as rows.
 */
export function groupScriptRuns<R extends ScriptRunRow>(rows: readonly R[]): RunsEntry<R>[] {
  const byProject = new Map<string, R[]>()
  for (const r of rows) {
    if (!isScriptRunRow(r)) continue
    const list = byProject.get(r.projectId)
    if (list) list.push(r)
    else byProject.set(r.projectId, [r])
  }
  const out: RunsEntry<R>[] = []
  const placed = new Set<string>()
  for (const r of rows) {
    const runs = isScriptRunRow(r) ? byProject.get(r.projectId) : undefined
    if (!runs || runs.length < SCRIPT_RUNS_FOLD_FROM) {
      out.push({ kind: 'row', row: r })
      continue
    }
    if (placed.has(r.projectId)) continue
    placed.add(r.projectId)
    out.push({ kind: 'runs', projectId: r.projectId, projectName: r.projectName, rows: runs, working: runs.filter((x) => x.node!.dot === 'working').length })
  }
  return out
}

/** The folded row's words: *7 background runs · caprock-web*; the project only where the list mixes projects. */
export function scriptRunsLabel(n: number, projectName?: string): string {
  const what = `${n} background ${n === 1 ? 'run' : 'runs'}`
  return projectName ? `${what} · ${projectName}` : what
}
