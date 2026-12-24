/**
 * A project's Team (ADR-131): which agent is responsible for what in one
 * project. The daemon keeps it (`/v1/projects/{id}/team`), tells every
 * session started in the project, and starts the lead on a task given to the
 * team (`…/team/task`); the lead starts each teammate for its part with the
 * caprock MCP tool start_teammate. Contract: .ai/03-contracts.md § Project
 * team.
 */
import { call } from '@/lib/projects'

export interface TeamMember {
  agent: string
  /** What it is responsible for, in the user's words. */
  role: string
  lead: boolean
}

/** A session Caprock started for the team, not ended yet. */
export interface TeamSession {
  session_id: string
  agent: string
  role: string
  kind: 'lead' | 'teammate'
  started_by?: string
  started_at: number
  status?: string
}

export interface TeamView {
  team: TeamMember[]
  live: TeamSession[]
}

export interface TeamStart {
  session_id: string
  agent: string
  name: string
  kind: 'lead' | 'teammate'
}

/** The daemon's caps, mirrored so the card stops before it refuses. */
export const ROLE_MAX = 300
export const TASK_MAX = 8 << 10

function view(v: Partial<TeamView> | undefined): TeamView {
  return {
    team: Array.isArray(v?.team) ? v.team.filter((m) => m && typeof m.agent === 'string').map((m) => ({ agent: m.agent, role: m.role ?? '', lead: !!m.lead })) : [],
    live: Array.isArray(v?.live) ? v.live.filter((s) => s && typeof s.session_id === 'string') : [],
  }
}

const teamPath = (id: string) => `/v1/projects/${encodeURIComponent(id)}/team`

export const projectTeamApi = {
  get: async (projectId: string): Promise<TeamView> => view(await call<TeamView>('The project’s team', teamPath(projectId))),
  /** PUT: the whole team in order; an empty list removes it. */
  set: async (projectId: string, team: TeamMember[]): Promise<TeamView> =>
    view(await call<TeamView>('Saving the team', teamPath(projectId), { method: 'PUT', body: { team } })),
  /** Starts the lead with the task and the team. */
  task: async (projectId: string, task: string): Promise<TeamStart> =>
    call<TeamStart>('Giving the team a task', `${teamPath(projectId)}/task`, { method: 'POST', body: { task } }),
}

/**
 * The rows as they will be saved: blank roles trimmed, empty rows (no agent)
 * dropped, and one lead — the first row when none is marked.
 */
export function cleanTeam(rows: readonly TeamMember[]): TeamMember[] {
  const out = rows.filter((r) => r.agent).map((r) => ({ agent: r.agent, role: r.role.replace(/\s+/g, ' ').trim(), lead: r.lead }))
  const lead = out.findIndex((r) => r.lead)
  return out.map((r, i) => ({ ...r, lead: lead < 0 ? i === 0 : i === lead }))
}

/** What is wrong with the rows before Save, or "". */
export function teamProblem(rows: readonly TeamMember[], label: (agent: string) => string): string {
  const seen = new Set<string>()
  for (const r of rows) {
    if (!r.agent) continue
    if (seen.has(r.agent)) return `${label(r.agent)} is on the team twice: one row per agent.`
    seen.add(r.agent)
    if (new TextEncoder().encode(r.role.trim()).length > ROLE_MAX) return `What ${label(r.agent)} is responsible for is too long.`
  }
  return ''
}

/** The team's lead, or the first row. */
export function leadOf(team: readonly TeamMember[]): TeamMember | undefined {
  return team.find((m) => m.lead) ?? team[0]
}

/** One line under the task box: who starts and who may follow. */
export function taskHint(team: readonly TeamMember[], label: (agent: string) => string): string {
  const lead = leadOf(team)
  if (!lead) return ''
  const others = team.filter((m) => m !== lead).map((m) => label(m.agent))
  if (!others.length) return `Starts ${label(lead.agent)} with the task.`
  return `Starts ${label(lead.agent)}, the lead; it starts ${joinNames(others)} for ${others.length === 1 ? 'its part' : 'their parts'}.`
}

function joinNames(names: string[]): string {
  if (names.length < 2) return names[0] ?? ''
  return `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`
}
