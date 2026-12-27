/**
 * The work report's figures (ADR-134, .ai/04-ui.md § Work report): what is
 * left of the daemon's answer once the person has taken repositories out, and
 * the same report as text. Every total is counted here from the rows shown,
 * so nothing of a repository taken out stays in a sum.
 *
 * It is about the work: no person is named, ranked or compared, and nothing
 * here reads a prompt, code or a command.
 */
import { money, rangeLabel } from './week'
import { cloudAgentName } from './cloudAgent'
import { agentName } from '@/components/Characters'
import { dateWords } from './dateformat'

export interface WorkReportAgent { agent: string; cost_usd: number; no_pr_usd: number }
export interface WorkReportPR { number: number; title?: string; merged_at: number; cost_usd: number; agents: Record<string, number>; /** A cloud agent opened it: its spend is not in cost_usd. */ cloud_agent?: string }
export interface WorkReportRepo {
  /** The GitHub owner/name, else the folder; '' for the sessions outside a repository. */
  key: string
  name: string
  github: boolean
  agents: WorkReportAgent[]
  prs: WorkReportPR[]
  unpriced_turns?: number
}
/** GET /v1/work-report. */
export interface WorkReport {
  days: number
  start: string
  end: string
  /** Caprock's record starts on this day, inside the period. */
  recorded_from?: string
  github_connected: boolean
  /** The period's pull requests are still being read from GitHub. */
  reading?: boolean
  repos: WorkReportRepo[]
}

export type ReportDays = 7 | 30 | 90
export const REPORT_DAYS: readonly ReportDays[] = [7, 30, 90]

/** What the person left out: repositories by key, and the pull requests' titles. Remembered on this device. */
export interface ReportChoice { hidden: string[]; titles: boolean }
const CHOICE_KEY = 'caprock.workReport'

export function loadReportChoice(): ReportChoice {
  try {
    const v = JSON.parse(localStorage.getItem(CHOICE_KEY) ?? '{}') as Partial<ReportChoice>
    return { hidden: Array.isArray(v.hidden) ? v.hidden.filter((x): x is string => typeof x === 'string') : [], titles: v.titles !== false }
  } catch { return { hidden: [], titles: true } }
}

export function saveReportChoice(c: ReportChoice): void {
  try { localStorage.setItem(CHOICE_KEY, JSON.stringify(c)) } catch { /* this sheet only */ }
}

/** Fewer merged pull requests than this, and the report says the average is thin. */
export const FEW_PRS = 5
/** Rows a list shows before "and N more". */
export const REPO_ROWS = 10
export const PR_ROWS = 10

/** `merged` and `noPR` are absent for a repository not on GitHub: its pull requests are not known, so neither is what is tied to none. */
export interface ReportRepoRow { key: string; name: string; merged?: number; average?: number; spend: number; noPR?: number }
export interface ReportAgentRow { agent: string; name: string; prs: number; onPRs: number; spend: number }
export interface ReportPRRow { repo: string; number: number; title: string; at: number; cost: number; cloud?: boolean }

export interface ReportFigures {
  range: string
  days: number
  merged: number
  /** The mean over the merged pull requests with a cost; absent with none. */
  average?: number
  /** All spend but that in repositories not on GitHub: what noPR is a part of. */
  spend: number
  noPR: number
  repos: ReportRepoRow[]
  agents: ReportAgentRow[]
  prs: ReportPRRow[]
  notes: string[]
}

const sum = (ns: number[]) => ns.reduce((a, b) => a + b, 0)
const many = (n: number, one: string, more = `${one}s`) => `${n} ${n === 1 ? one : more}`

/** The name a repository's row carries: the sessions outside one are said so. */
export const repoName = (r: Pick<WorkReportRepo, 'key' | 'name'>) => r.name || 'Outside a repository'

/** The mean cost of the pull requests with one, and how many had none. */
function mean(prs: WorkReportPR[]): { average?: number; bare: number } {
  const priced = prs.filter((p) => p.cost_usd > 0)
  return { average: priced.length ? sum(priced.map((p) => p.cost_usd)) / priced.length : undefined, bare: prs.length - priced.length }
}

export function reportFigures(rep: WorkReport, hidden: readonly string[] = []): ReportFigures {
  const kept = rep.repos.filter((r) => !hidden.includes(r.key))
  const all = kept.flatMap((r) => r.prs)
  const { average, bare } = mean(all)
  const agents = new Map<string, ReportAgentRow>()
  const row = (agent: string) => {
    let a = agents.get(agent)
    if (!a) agents.set(agent, a = { agent, name: agentName(agent), prs: 0, onPRs: 0, spend: 0 })
    return a
  }
  for (const r of kept) for (const a of r.agents) row(a.agent).spend += a.cost_usd
  for (const p of all) for (const [agent, cost] of Object.entries(p.agents)) { const a = row(agent); a.prs++; a.onPRs += cost }
  const unpriced = sum(kept.map((r) => r.unpriced_turns ?? 0))
  // Known to have no pull request, or known by GitHub: the sessions outside a repository count, a repository elsewhere does not.
  const known = (r: WorkReportRepo) => r.github || r.key === ''
  const spendOf = (rs: WorkReportRepo[]) => sum(rs.flatMap((r) => r.agents.map((a) => a.cost_usd)))
  const noPROf = (rs: WorkReportRepo[]) => sum(rs.flatMap((r) => r.agents.map((a) => a.no_pr_usd)))
  const elsewhere = kept.filter((r) => !known(r))

  const notes: string[] = []
  if (rep.recorded_from) notes.push(`Caprock has been recording here since ${rangeLabel(rep.recorded_from, rep.recorded_from)}, so this covers less than ${rep.days} days.`)
  if (all.length === 0) notes.push('No merged pull request with recorded agent work in this period, so there is no average.')
  else if (all.length < FEW_PRS) notes.push(`Only ${many(all.length, 'merged pull request')}: too few for the average to say much.`)
  if (rep.reading) notes.push('Pull requests are still being read from GitHub: the count may grow.')
  if (!rep.github_connected) notes.push('GitHub is not connected in Caprock, so only pull requests the agents opened and merged themselves are sure to be counted.')
  if (elsewhere.length > 0) notes.push(`${many(elsewhere.length, 'repository is', 'repositories are')} not on GitHub (${money(spendOf(elsewhere))} spent): merges there are not known, so ${elsewhere.length === 1 ? 'it is' : 'they are'} only in the Spend columns.`)
  if (bare > 0) notes.push(`${many(bare, 'merged pull request has', 'merged pull requests have')} no recorded cost and ${bare === 1 ? 'is' : 'are'} not in the average.`)
  const cloud = all.filter((p) => p.cloud_agent)
  if (cloud.length > 0) notes.push(`${many(cloud.length, 'merged pull request was', 'merged pull requests were')} opened by an agent in the cloud (${[...new Set(cloud.map((p) => cloudAgentName(p.cloud_agent!)))].sort().join(', ')}). What it spent there is not counted, so ${cloud.length === 1 ? 'its cost is' : 'their costs are'} higher than shown.`)
  if (unpriced > 0) notes.push(`${many(unpriced, 'model reply has', 'model replies have')} no list price and ${unpriced === 1 ? 'is' : 'are'} not in the spend.`)

  return {
    range: rangeLabel(rep.start, rep.end), days: rep.days, merged: all.length, average,
    spend: spendOf(kept.filter(known)),
    noPR: noPROf(kept.filter(known)),
    repos: kept.map((r) => ({
      key: r.key, name: repoName(r), merged: r.github ? r.prs.length : undefined, average: mean(r.prs).average,
      spend: spendOf([r]), noPR: known(r) ? noPROf([r]) : undefined,
    })),
    agents: [...agents.values()].sort((a, b) => b.spend - a.spend || a.name.localeCompare(b.name)),
    prs: kept.flatMap((r) => r.prs.map((p) => ({ repo: repoName(r), number: p.number, title: p.title ?? '', at: p.merged_at, cost: p.cost_usd, cloud: !!p.cloud_agent })))
      .sort((a, b) => b.at - a.at),
    notes,
  }
}

export const REPORT_TITLE = 'My work with coding agents'
export const REPORT_PRICE_NOTE = 'Costs are estimated at API list prices. They are not a bill.'
export const REPORT_COUNT_NOTE = 'Merged pull requests an agent on this computer worked on. The cost of one is all the agent work on it, also from before this period or from another folder.'
export const REPORT_TEAM_LINE = 'Caprock Teams shows the same for the whole team:'

/** A cost in a table: a dash when there is none. */
export const cost = (v: number | undefined) => (v ? money(v) : '–')

/** A pull request's cost, saying when a cloud agent's part is missing from it. */
export const prCost = (p: Pick<ReportPRRow, 'cost' | 'cloud'>) => (p.cloud ? `${cost(p.cost)} + cloud` : cost(p.cost))

const day = (ms: number) => dateWords(new Date(ms), 'en-US', { month: 'short', day: 'numeric' })
export { day as reportDay }

/** The same report as Markdown, for a message or a document. */
export function reportText(f: ReportFigures, o: { titles: boolean; teamURL?: string }): string {
  const cell = (s: string | number) => String(s).replace(/\|/g, '\\|').replace(/\s+/g, ' ')
  const table = (head: string[], rows: (string | number)[][]) =>
    [head, head.map(() => '---'), ...rows].map((r) => `| ${r.map(cell).join(' | ')} |`).join('\n')
  const out = [
    `**${REPORT_TITLE}** · ${f.range}`,
    [
      `- Merged pull requests: ${f.merged}`,
      `- Average cost of one: ${cost(f.average)}`,
      `- Spend tied to no pull request: ${money(f.noPR)} of ${money(f.spend)}`,
    ].join('\n'),
    table(['Repository', 'Merged', 'Average', 'Spend', 'No pull request'], f.repos.map((r) => [r.name, r.merged ?? '–', cost(r.average), cost(r.spend), cost(r.noPR)])),
    table(['Agent', 'Pull requests', 'Cost of those', 'Spend'], f.agents.map((a) => [a.name, a.prs, cost(a.onPRs), cost(a.spend)])),
  ]
  if (f.prs.length > 0) {
    const shown = f.prs.slice(0, PR_ROWS).map((p) => `- ${p.repo} #${p.number}${o.titles && p.title ? ` ${p.title.replace(/\s+/g, ' ')}` : ''} · ${day(p.at)} · ${prCost(p)}`)
    if (f.prs.length > PR_ROWS) shown.push(`- and ${f.prs.length - PR_ROWS} more`)
    out.push(shown.join('\n'))
  }
  out.push([REPORT_PRICE_NOTE, REPORT_COUNT_NOTE, ...f.notes].join(' '))
  if (o.teamURL) out.push(`${REPORT_TEAM_LINE} ${o.teamURL}`)
  return out.join('\n\n')
}
