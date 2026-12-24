/**
 * A project's Team on its page (ADR-131; a non-developer's request,
 * translated: "I have projects where both Claude and Codex work; I write each
 * of them instructions separately and babysit each separately. It would be
 * great to write in one window that Codex is responsible for data scraping
 * and content, and Claude for building and deploying landing pages").
 *
 *  - **The team**: rows of an installed agent and what it is responsible
 *    for, one of them the lead (the first by default). Every session started
 *    in the project is told the team, its own part and the teammates running
 *    now. Empty, one sentence and *Set up a team*.
 *  - **Give the team a task**, once there is a team: one box. Start starts
 *    the lead in the project's folder with the task and the team; the lead
 *    does its part and starts each teammate for its part (start_teammate).
 *    Each appears in the sidebar under the project, named for its part.
 *  - **Running for the team**: the sessions Caprock started for it that have
 *    not ended, a click opens one.
 *
 * Its own component with one mount point on the project's page
 * (AppShell's EmptyWorkspace), beside ProjectInstructions.
 */
import { useCallback, useEffect, useMemo, useState } from 'react'
import { errText } from '@/lib/api'
import type { Project } from '@/lib/projects'
import { agentLabel, isCustomAgent, startable, useAgentCatalog } from '@/components/AgentPicker'
import { cleanTeam, leadOf, projectTeamApi, taskHint, teamProblem, TASK_MAX, type TeamMember, type TeamView } from '@/lib/projectTeam'

/** Examples in the role field, so a first team reads as the request did. */
const ROLE_EXAMPLES = ['landing pages and deploy', 'data scraping, content', 'tests and reviews']

export function ProjectTeam({ project, onOpen }: {
  project: Project
  /** Opens a session the team started: after a task, and from *Running for the team*. */
  onOpen?: (sessionId: string, title: string) => void
}) {
  const catalog = useAgentCatalog()
  // Built-in agents only: a custom agent is a command Caprock runs as given,
  // and a teammate is started with a brief the daemon writes.
  const installed = useMemo(() => startable(catalog.entries).filter((a) => !isCustomAgent(a)) as string[], [catalog.entries])
  const label = useCallback((a: string) => agentLabel(a, catalog.entries), [catalog.entries])

  const [team, setTeam] = useState<TeamView | null>(null)
  const [loadError, setLoadError] = useState('')
  const [editing, setEditing] = useState(false)
  const [rows, setRows] = useState<TeamMember[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  // Only a listed project has a team: a project found from sessions alone
  // ("dir:…") has no row to keep one under, and nothing is asked for it.
  const listed = /^\d+$/.test(project.id)
  const load = useCallback(() => {
    if (!listed) return
    let alive = true
    projectTeamApi.get(project.id).then(
      (v) => { if (alive) { setTeam(v); setLoadError('') } },
      (e) => { if (alive) setLoadError(errText(e)) },
    )
    return () => { alive = false }
  }, [project.id, listed])
  useEffect(() => load(), [load])
  // While the team has sessions running, their list follows them.
  const running = (team?.live.length ?? 0) > 0
  useEffect(() => {
    if (!running) return
    const t = setInterval(load, 15_000)
    return () => clearInterval(t)
  }, [running, load])

  const startEdit = () => {
    setError('')
    if (team?.team.length) {
      setRows(team.team.map((m) => ({ ...m })))
    } else {
      // A first team: the first two installed agents, Claude Code first.
      const pick = [...installed].sort((a, b) => (a === 'claude' ? -1 : b === 'claude' ? 1 : 0)).slice(0, 2)
      setRows((pick.length ? pick : ['claude']).map((agent, i) => ({ agent, role: '', lead: i === 0 })))
    }
    setEditing(true)
  }

  const setRow = (i: number, patch: Partial<TeamMember>) => setRows((rs) => rs.map((r, j) => (j === i ? { ...r, ...patch } : patch.lead ? { ...r, lead: false } : r)))
  const removeRow = (i: number) => setRows((rs) => rs.filter((_, j) => j !== i))
  const unused = installed.filter((a) => !rows.some((r) => r.agent === a))
  const addRow = () => { const next = unused[0]; if (next) setRows((rs) => [...rs, { agent: next, role: '', lead: false }]) }
  const problem = teamProblem(rows, label)

  const save = async (next: TeamMember[]) => {
    setBusy(true)
    setError('')
    try {
      setTeam(await projectTeamApi.set(project.id, next))
      setEditing(false)
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const members = team?.team ?? []
  const has = members.length > 0

  if (!listed || (!team && !loadError)) return null
  if (loadError && !team) {
    // An older daemon has no team: the card stays away rather than erring.
    return null
  }

  return (
    <section aria-label="Team" className="grid min-w-0 grid-cols-[minmax(0,1fr)] overflow-hidden rounded-[10px] border border-[var(--app-hairline)]" data-project-team>
      <div className="grid min-w-0 gap-2 px-3.5 py-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <span aria-hidden="true" className={`h-2 w-2 shrink-0 rounded-full ${has ? 'bg-ok' : 'border border-[var(--app-hairline-strong)]'}`} />
          <span className="text-[13.5px] font-medium text-fg">Team</span>
          {has && !editing && <span className="text-[13.5px] tabular-nums text-fg">{members.length === 1 ? '1 agent' : `${members.length} agents`}</span>}
          {has && !editing && (
            <button type="button" onClick={startEdit} aria-label="Edit the team" title="Change who is on the team and what each is responsible for"
              className="ml-auto h-[28px] rounded-[7px] border border-[var(--app-hairline)] px-3 text-[13px] text-fg hover:bg-[var(--app-row-hover)]">Edit</button>
          )}
        </div>

        {!has && !editing && (
          <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 pl-[18px]">
            <p className="min-w-0 flex-1 text-[12.5px] leading-snug text-fg-muted">Say which agent does what here, and every session in this project knows its part and its teammates.</p>
            <button type="button" onClick={startEdit} className="h-[28px] shrink-0 rounded-[7px] bg-accent px-3 text-[13px] font-medium text-bg">Set up a team</button>
          </div>
        )}

        {has && !editing && (
          <ul aria-label="Who is responsible for what" className="grid min-w-0 gap-1 pl-[18px]">
            {members.map((m) => (
              <li key={m.agent} className="flex min-w-0 items-baseline gap-2 text-[13px]">
                <span className="shrink-0 font-medium text-fg">{label(m.agent)}</span>
                {m.lead && <span className="shrink-0 rounded-[4px] bg-[var(--app-row-hover)] px-1.5 text-[11.5px] text-fg-muted" title="Gets the team's tasks first and starts teammates for their parts">lead</span>}
                <span className="min-w-0 truncate text-fg-muted" title={m.role}>{m.role || 'nothing written yet'}</span>
              </li>
            ))}
          </ul>
        )}

        {editing && (
          <TeamEditor
            rows={rows}
            agents={installed}
            label={label}
            onRow={setRow}
            onRemove={removeRow}
            onAdd={unused.length ? addRow : undefined}
            problem={problem}
            error={error}
            busy={busy}
            onCancel={() => setEditing(false)}
            onSave={() => void save(cleanTeam(rows))}
            onRemoveTeam={has ? () => void save([]) : undefined}
          />
        )}
      </div>

      {has && !editing && <TeamTask projectId={project.id} team={members} label={label} onStarted={(s) => { load(); onOpen?.(s.session_id, s.name) }} />}

      {has && !editing && team && team.live.length > 0 && (
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 border-t border-[var(--app-hairline)] px-3.5 py-2.5" data-team-live>
          <span className="text-[12.5px] text-fg-muted">Running for the team</span>
          {team.live.map((s) => {
            const title = `${label(s.agent)}${s.kind === 'lead' ? ' (lead)' : ''}${s.role ? ` · ${s.role}` : ''}`
            return (
              <button key={s.session_id} type="button" onClick={() => onOpen?.(s.session_id, title)} title={`Open ${title}`}
                className="h-[24px] max-w-[260px] truncate rounded-[6px] border border-[var(--app-hairline)] px-2 text-[12px] text-fg hover:bg-[var(--app-row-hover)]">
                {title}
              </button>
            )
          })}
        </div>
      )}
    </section>
  )
}

function TeamEditor({ rows, agents, label, onRow, onRemove, onAdd, problem, error, busy, onCancel, onSave, onRemoveTeam }: {
  rows: TeamMember[]
  agents: string[]
  label: (a: string) => string
  onRow: (i: number, patch: Partial<TeamMember>) => void
  onRemove: (i: number) => void
  onAdd?: () => void
  problem: string
  error: string
  busy: boolean
  onCancel: () => void
  onSave: () => void
  onRemoveTeam?: () => void
}) {
  return (
    <div className="grid min-w-0 gap-2 pl-[18px]" data-team-editor>
      <div className="grid min-w-0 gap-1.5">
        {rows.map((r, i) => {
          // An agent no longer installed stays choosable in its own row.
          const choices = agents.includes(r.agent) ? agents : [r.agent, ...agents]
          return (
            <div key={i} className="flex min-w-0 items-center gap-2" data-team-row>
              <select
                aria-label={`Agent ${i + 1}`}
                className="input h-[30px] w-[132px] shrink-0"
                style={{ fontFamily: 'var(--font-sans)', fontSize: 13, padding: '0 8px', borderRadius: 7 }}
                value={r.agent}
                onChange={(e) => onRow(i, { agent: e.target.value })}
              >
                {choices.map((a) => <option key={a} value={a} disabled={a !== r.agent && rows.some((o) => o.agent === a)}>{label(a)}</option>)}
              </select>
              <input
                aria-label={`What ${label(r.agent)} is responsible for`}
                className="input h-[30px] min-w-0 flex-1"
                style={{ fontFamily: 'var(--font-sans)', fontSize: 13, padding: '0 9px', borderRadius: 7 }}
                placeholder={`Responsible for… e.g. ${ROLE_EXAMPLES[i % ROLE_EXAMPLES.length]}`}
                value={r.role}
                onChange={(e) => onRow(i, { role: e.target.value })}
                onKeyDown={(e) => { if (e.key === 'Enter' && !e.nativeEvent.isComposing && !busy && !problem) { e.preventDefault(); onSave() } }}
              />
              <label className="flex shrink-0 items-center gap-1 text-[12.5px] text-fg-muted" title="The lead gets the team's tasks first and starts teammates for their parts">
                <input type="radio" name="team-lead" className="h-3.5 w-3.5 accent-[var(--color-accent)]" checked={r.lead} onChange={() => onRow(i, { lead: true })} aria-label={`${label(r.agent)} is the lead`} />
                Lead
              </label>
              <button type="button" onClick={() => onRemove(i)} aria-label={`Remove ${label(r.agent)} from the team`} title="Remove from the team"
                className="h-[26px] w-[26px] shrink-0 rounded-[6px] text-[15px] leading-none text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-fg">×</button>
            </div>
          )
        })}
      </div>
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        {onAdd && (
          <button type="button" onClick={onAdd} className="h-[28px] rounded-[7px] px-2 text-[13px] text-accent hover:bg-[var(--app-row-hover)]">+ Add an agent</button>
        )}
        {onRemoveTeam && (
          <button type="button" onClick={onRemoveTeam} disabled={busy} className="h-[28px] rounded-[7px] px-2 text-[13px] text-fg-muted hover:text-danger">Remove the team</button>
        )}
        {(problem || error) && <p role="alert" className="min-w-0 flex-1 truncate text-[12px] text-danger" title={problem || error}>{problem || error}</p>}
        <button type="button" onClick={onCancel} className="ml-auto h-[30px] rounded-[7px] px-3 text-[13px] text-fg-muted hover:text-fg">Cancel</button>
        <button type="button" disabled={busy || !!problem} onClick={onSave} className="h-[30px] rounded-[7px] bg-accent px-3.5 text-[13px] font-medium text-bg disabled:opacity-50">
          {busy ? 'Saving…' : 'Save'}
        </button>
      </div>
    </div>
  )
}

function TeamTask({ projectId, team, label, onStarted }: {
  projectId: string
  team: TeamMember[]
  label: (a: string) => string
  onStarted: (s: { session_id: string; name: string }) => void
}) {
  const [task, setTask] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [started, setStarted] = useState('')
  const lead = leadOf(team)
  const tooLong = new TextEncoder().encode(task.trim()).length > TASK_MAX
  const start = async () => {
    if (!task.trim() || busy || tooLong) return
    setBusy(true)
    setError('')
    try {
      const s = await projectTeamApi.task(projectId, task.trim())
      setTask('')
      setStarted(s.name || (lead ? label(lead.agent) : 'The lead'))
      onStarted(s)
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="grid min-w-0 gap-1.5 border-t border-[var(--app-hairline)] px-3.5 py-3" data-team-task>
      <label htmlFor="team-task" className="text-[13px] font-medium text-fg">Give the team a task</label>
      <textarea
        id="team-task"
        className="input min-h-[64px] resize-y leading-relaxed"
        style={{ fontFamily: 'var(--font-sans)', fontSize: 13.5, padding: '8px 10px', borderRadius: 7 }}
        placeholder="e.g. Make a landing page for the spring sale with this week's prices from example.com, and deploy it."
        value={task}
        onChange={(e) => { setTask(e.target.value); setStarted('') }}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.nativeEvent.isComposing) { e.preventDefault(); e.stopPropagation(); void start() }
        }}
      />
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        {error ? (
          <p role="alert" className="min-w-0 flex-1 truncate text-[12px] text-danger" title={error}>{error}</p>
        ) : started ? (
          <p role="status" className="min-w-0 flex-1 truncate text-[12.5px] text-fg-muted">Started {started}.</p>
        ) : (
          <p className="min-w-0 flex-1 truncate text-[12.5px] text-fg-muted" title={taskHint(team, label)}>{tooLong ? 'The task is too long: point at a file instead.' : taskHint(team, label)}</p>
        )}
        <button type="button" disabled={busy || !task.trim() || tooLong} onClick={() => void start()} className="h-[30px] shrink-0 rounded-[7px] bg-accent px-3.5 text-[13px] font-medium text-bg disabled:opacity-50">
          {busy ? 'Starting…' : 'Start'}
        </button>
      </div>
    </div>
  )
}
