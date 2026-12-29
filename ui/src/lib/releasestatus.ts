/**
 * The release's own status (.ai/04-ui.md § Release plan, *The release
 * status*; owner, 2026-10-16, translated: "I don't have a release indicator
 * … it's not clear how releases go and where"): which release is under way,
 * why it is that number, and where it is along
 * merged → release PR → CI → tag → builds → published → site, drawn as the
 * pull request rows' pills (components/Journey JourneyPills). Pure.
 *
 * Every stage is read from what the daemon already has, never guessed
 * (rule 6): the tags and changelog entries (`GET /v1/work`), the listed pull
 * requests and their board cards, the published releases with their asset
 * counts (the Pipeline answer) and the newest release run
 * (`…/ci/release`). A stage nothing read can say is drawn neutral with
 * *not known* on hover — the site's deploy always is. A tagged version's
 * release pull request and its CI are done whether or not the pull request
 * is listed: the tag says it merged.
 *
 * Which release it is:
 * - **a release pull request** (`chore(release): 1.2.3`, `release: v1.2.3`,
 *   or a head branch `chore/release-1.2.3`), open or merged, for a version
 *   past every known tag — that version;
 * - else **the newest tag while its release run is unfinished, red, or has
 *   published nothing yet** — that tag (`phase` `tagged`): the work merged
 *   since is the release after it;
 * - else, with work merged or changelog entries waiting, **the predicted
 *   next version** (lib/releaseplan nextVersion);
 * - else none (`phase` `idle`): only the last release line is said.
 */
import type { CIState, ReleaseCI, WorkRepo } from './api'
import type { BranchPR } from './branches'
import { checkCounts, checkTone, ciTone, keyStep, nameOS, sumChecks, type ChecksSummary, type CITone, type PipeNode } from './ci'
import type { PullRequest } from './github'
import type { JourneyPillStep } from './journey'
import { AGENT_COST_NOTE, costText, type BoardCard, type BoardRelease } from './prboard'
import { mergedEntries, nextVersion, parseVersion, type Bump } from './releaseplan'

export type ReleaseStageKey = 'merged' | 'pr' | 'ci' | 'tag' | 'builds' | 'published' | 'site'
export const RELEASE_STAGES: readonly ReleaseStageKey[] = ['merged', 'pr', 'ci', 'tag', 'builds', 'published', 'site']

export interface ReleaseStage extends JourneyPillStep {
  key: ReleaseStageKey
}

export interface ReleaseStatus {
  /** pre: not tagged yet; tagged: the tag is pushed, its release under way; idle: nothing waiting. */
  phase: 'pre' | 'tagged' | 'idle'
  /** "0.127.0", no "v"; absent when no rule says it. */
  version?: string
  bump?: Bump | 'major'
  /** "minor · a feature since v0.126.0"; absent with no version. */
  why?: { text: string; title: string }
  /** Empty when idle. */
  stages: ReleaseStage[]
  /** The stage it is at now; absent when every knowable one is done, or idle. */
  current?: ReleaseStageKey
  /** The newest published release that is not this one. */
  last?: { tag: string; url?: string; at: number; assets?: number; prerelease?: boolean }
  /** The release pull request for this version, when one is listed; `checks`, its own checks' read when one was passed in. */
  pr?: { number: number; merged: boolean; checks?: PRChecksRead }
  /** The batch pull request the changelog entries not merged yet are on (`unreleased.via`). */
  batch?: number
}

export interface ReleaseStatusInput {
  /** The last tag as git has it (`WorkRepo.tags.last`). */
  lastTag?: { name: string; at: number }
  unreleased?: WorkRepo['unreleased']
  /** Pull requests merged since the last tag (the plan's merged rows). */
  merged: number
  prs: readonly BranchPR[]
  cards?: readonly BoardCard[]
  /** Published releases, newest first (`board.releases`). */
  releases: readonly BoardRelease[]
  /** The repository's newest release run. */
  run?: ReleaseCI
  /**
   * A pull request's own checks as the CI section last read them (its
   * `ci:` or `prs:` answer, lib/deckCache): used for the release pull
   * request when the numbers match, over the board card's state, with the
   * counts the card does not carry.
   */
  checks?: PRChecksRead
}

/** One pull request's checks as read: the state and how many of them finished. */
export interface PRChecksRead {
  number: number
  state: NonNullable<BoardCard['ci']>
  /** Checks finished (passed, failed, skipped or given no machine) of `total`. */
  done: number
  total: number
  /** The failed checks' names, at most three. */
  failed?: string[]
  /** Every check in the order GitHub lists them, for the squares beside the words (CheckSquares). */
  jobs?: CheckSquare[]
}

/**
 * One check job as a square beside the release's words (owner, 2026-11-30,
 * translated: "status squares like a progress bar for the checks"): its name
 * and state, in the jobs' own order so a square never moves as they finish.
 */
export interface CheckSquare {
  name: string
  state: CITone
  /** What the hover card lists beside the name (squaresSummary): when it ran, on which system, the step it failed at, its page. */
  started_at?: number
  completed_at?: number
  os?: string
  step?: string
  jobId?: number
  url?: string
}

/** The squares' checks as the CI section's hover card lists them (components/CheckSummary CheckList), each keyed by its square's place. */
export function squaresSummary(jobs: readonly CheckSquare[], now: number): ChecksSummary {
  return sumChecks(jobs.map((j, i): PipeNode => {
    const end = j.completed_at || (j.state === 'running' ? now : 0)
    const ms = j.started_at && end > j.started_at ? end - j.started_at : undefined
    return { key: squareKey(i), name: j.name, tone: j.state, ms, os: j.os || nameOS(j.name), step: j.step, jobId: j.jobId, url: j.url }
  }), jobs, now)
}

/** The key squaresSummary gives the square at `i`. */
export const squareKey = (i: number) => `q${i}`

const CHECKS_STATE: Record<PullRequest['checks']['state'], PRChecksRead['state']> = { pending: 'running', fail: 'fail', pass: 'pass', none: 'none', no_runner: 'no_runner' }

/**
 * A pull request's live checks (lib/github PullRequest) as PRChecksRead,
 * counted as every CI view counts them (lib/ci checkCounts), so the release
 * section's *6 of 16* is the CI section's.
 */
export function checksRead(number: number, checks: PullRequest['checks'] | undefined): PRChecksRead | undefined {
  const state = checks && CHECKS_STATE[checks.state]
  if (!checks || !state) return undefined
  const c = checkCounts(checks.items)
  const failed = checks.items.filter((x) => x.state === 'fail').map((x) => x.name).slice(0, 3)
  const jobs = checks.items.map((x): CheckSquare => ({ name: x.name, state: checkTone(x), started_at: x.started_at, completed_at: x.completed_at, jobId: x.job_id || undefined, url: x.url }))
  return { number, state, done: c.total - c.running - c.queued, total: c.total, ...(failed.length ? { failed } : {}), ...(jobs.length ? { jobs } : {}) }
}

/** "v0.126.0" → "0.126.0"; undefined for a tag that is not x.y.z. */
export function plainVersion(tag: string | undefined): string | undefined {
  const p = tag ? parseVersion(tag) : undefined
  return p ? p.v.join('.') : undefined
}

function cmp(a: string, b: string): number {
  const x = parseVersion(a)?.v, y = parseVersion(b)?.v
  if (!x || !y) return 0
  return x[0] - y[0] || x[1] - y[1] || x[2] - y[2]
}

const RELEASE_TITLE = /^(?:chore\(release\)|release)!?\s*:?\s*v?(\d+\.\d+\.\d+)\b/i

/** The version a release pull request's title names: "chore(release): 0.126.0 (#724)" → "0.126.0". */
export function releasePRVersion(title: string | undefined): string | undefined {
  return title ? RELEASE_TITLE.exec(title.trim())?.[1] : undefined
}

const RELEASE_BRANCH = /^(?:chore\/)?release[-/]v?(\d+\.\d+\.\d+)$/i

/** The version a release branch names: "chore/release-0.191.0" → "0.191.0", "release/v1.2.3" → "1.2.3". */
export function releaseBranchVersion(head: string | undefined): string | undefined {
  return head ? RELEASE_BRANCH.exec(head.trim())?.[1] : undefined
}

/** A pull request's release version: its title's (`chore(release): 0.191.0`), else its head branch's (`chore/release-0.191.0`). */
export function releaseVersionOf(p: Pick<BranchPR, 'title' | 'head'>): string | undefined {
  return releasePRVersion(p.title) ?? releaseBranchVersion(p.head)
}

/** The bump from one version to the next. */
export function bumpBetween(from: string | undefined, to: string): ReleaseStatus['bump'] {
  const a = from ? parseVersion(from)?.v : undefined, b = parseVersion(to)?.v
  if (!a || !b) return undefined
  if (b[0] !== a[0]) return 'major'
  if (b[1] !== a[1]) return 'minor'
  return 'patch'
}

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

/** A pull request title's Conventional Commits kind, as the release panel lists it. */
export interface PRKind {
  /** "feat", "fix", "deps" (a `deps` scope), "perf", "chore", …; absent when the title says no known kind. */
  label?: string
  /** The rest of the title, its first letter capitalised; the whole title when no kind is said. */
  text: string
  /** The bump it calls for: major with `!` or BREAKING, minor for feat, patch for any other kind said. */
  bump?: Bump | 'major'
}

/** The kinds a title may open with; any other word before a colon ("brain: …") is not a kind. */
export const PR_KINDS = ['feat', 'fix', 'perf', 'chore', 'deps', 'docs', 'refactor', 'test', 'ci', 'build', 'style', 'revert', 'security'] as const

const KIND_TITLE = /^([a-z]+)(?:\(([^)]*)\))?(!)?:\s*(.*)$/i

/**
 * "feat(app): the menu bar panel…" → feat, "The menu bar panel…", minor;
 * "chore(deps): bump x" → deps, "Bump x", patch; "fix!: …" → major. A title
 * opening with no known kind keeps its words and says no bump.
 */
export function prKind(title: string): PRKind {
  const t = title.trim()
  const m = KIND_TITLE.exec(t)
  const type = m?.[1]?.toLowerCase()
  if (!m || !type || !(PR_KINDS as readonly string[]).includes(type)) return { text: t }
  const scope = m[2]?.trim().toLowerCase()
  const rest = (m[4] ?? '').trim()
  const breaking = !!m[3] || /\bBREAKING\b/.test(t)
  const label = scope === 'deps' || scope === 'deps-dev' ? 'deps' : type
  const bump: PRKind['bump'] = breaking ? 'major' : type === 'feat' ? 'minor' : 'patch'
  return { label, text: rest ? rest[0]!.toUpperCase() + rest.slice(1) : t, bump }
}

const BUMP_RANK: Record<Bump | 'major', number> = { patch: 1, minor: 2, major: 3 }

/** A predicted version raised from one bump to a bigger one: 0.189.2 (patch) → 0.190.0 (minor), → 1.0.0 (major). */
export function raiseVersion(version: string, from: Bump | 'major', to: Bump | 'major'): string | undefined {
  const v = parseVersion(version)?.v
  if (!v || BUMP_RANK[to] <= BUMP_RANK[from]) return undefined
  if (to === 'major') return `${v[0] + 1}.0.0`
  return `${v[0]}.${v[1] + 1}.0`
}

/**
 * The version the open pull requests would make: the heading says it in
 * place of the default branch's (owner, 2026-11-25: two numbers read as out
 * of sync), the pull requests as rows under it.
 */
export interface NextHint {
  version: string
  bump: Bump | 'major'
  /** "waits for #1072", "waits for #1072, #1080", "waits for 3 PRs": beside the bump in the heading. */
  waits: string
  /** "3 features and 1 fix waiting": on hover; the pull requests themselves are rows under the line. */
  sub: string
  title: string
  numbers: number[]
}

/** How many pull requests the hint draws as rows before "+N more". */
export const HINT_ROWS = 5

/**
 * What the version would be once the open pull requests land (owner,
 * 2026-11-23, variant 1A): the predicted version is what the default branch
 * holds; a feature still in an open pull request does not count yet. When
 * the pull requests' titles call for a bigger bump than the one predicted,
 * the version they would make; nothing when they would not change it, when
 * no version is predicted, or while a release is under way. A title with no
 * kind is not counted: the rule cannot say what it is.
 */
export function nextHint(s: Pick<ReleaseStatus, 'phase' | 'version' | 'bump' | 'pr'>, prs: readonly { number?: number; title: string }[]): NextHint | undefined {
  if (s.phase !== 'pre' || s.pr || !s.version || !s.bump) return undefined
  const known = prs.map((p) => ({ number: p.number, kind: prKind(p.title) })).filter((p) => p.kind.bump)
  if (!known.length) return undefined
  const top = known.reduce<Bump | 'major'>((b, p) => (BUMP_RANK[p.kind.bump!] > BUMP_RANK[b] ? p.kind.bump! : b), s.bump)
  const version = raiseVersion(s.version, s.bump, top)
  if (!version) return undefined
  const n = known.length
  const count = (f: (k: PRKind) => boolean) => known.filter((p) => f(p.kind)).length
  const breaking = count((k) => k.bump === 'major')
  const feats = count((k) => k.bump === 'minor')
  const fixes = count((k) => k.bump === 'patch' && k.label === 'fix')
  const other = n - breaking - feats - fixes
  const parts = [
    breaking ? plural(breaking, 'breaking change') : '',
    feats ? plural(feats, 'feature') : '',
    fixes ? plural(fixes, 'fix', 'fixes') : '',
    other ? `${other} other${other === 1 ? '' : 's'}` : '',
  ].filter(Boolean)
  const said = parts.length > 1 ? `${parts.slice(0, -1).join(', ')} and ${parts[parts.length - 1]}` : parts[0]!
  const numbers = known.map((p) => p.number).filter((x): x is number => x !== undefined)
  // Two numbers at most; more read as a count.
  const waits = numbers.length === n && n <= 2 ? `waits for ${numbers.map((x) => `#${x}`).join(', ')}` : `waits for ${n} PRs`
  const reason = top === 'major' ? 'a breaking change' : 'a feature'
  const title = `${s.version} is what the default branch holds now (${s.bump}). The open pull requests listed below, by their titles, hold ${reason}: once they land the next release would be ${version}. `
    + 'feat makes a minor release; fix, perf, chore and deps a patch; ! or BREAKING a major. A title that says no kind is not counted.'
  return { version, bump: top, waits, sub: `${said} waiting`, title, numbers }
}

/** Why the version is that number, from the changelog entries' kinds when read. */
function whyOf(version: string | undefined, bump: ReleaseStatus['bump'], since: string | undefined, u: WorkRepo['unreleased'], ruleTitle?: string): ReleaseStatus['why'] {
  if (!version || !bump) return undefined
  const added = u?.kinds?.Added ?? 0
  const rest = (u?.count ?? 0) - added
  const from = since ? ` since ${since}` : ''
  const counted = u && u.count > 0 && u.kinds
    ? bump === 'minor' ? ` (${plural(added, 'feature')}${rest > 0 ? `, ${rest} other` : ''})` : bump === 'patch' ? ` (${plural(u.count, 'entry', 'entries')})` : ''
    : ''
  const text = bump === 'minor' ? `minor · a feature${from}` : bump === 'patch' ? `patch · fixes only${from}` : `major${from}`
  const title = ruleTitle ?? 'A feature (an Added changelog entry) makes a minor release, fixes and other changes alone a patch (owner, 2026-10-15).'
  return { text: text + counted, title }
}

/** The release's status, from what is read; never a guess. */
export function releaseStatus(input: ReleaseStatusInput): ReleaseStatus {
  const { lastTag, unreleased: u, merged, prs, cards = [], releases, run, checks } = input
  const tags = new Set<string>()
  for (const t of [lastTag?.name, run?.tag, ...releases.map((r) => r.tag)]) {
    const v = plainVersion(t)
    if (v) tags.add(v)
  }
  const latest = [...tags].sort(cmp).pop()
  const relOf = (v: string) => releases.find((r) => plainVersion(r.tag) === v)
  const runOf = (v: string) => (run && plainVersion(run.tag) === v && run.state !== 'none' ? run : undefined)
  const prevOf = (v: string | undefined) => releases.find((r) => plainVersion(r.tag) !== v && (!v || cmp(r.tag, v) < 0))
  const lastLine = (r: BoardRelease | undefined): ReleaseStatus['last'] => r && { tag: r.tag, url: r.url, at: r.published_at, assets: r.assets, prerelease: r.prerelease }

  // A release pull request past every tag, open or merged, the newest.
  const relPRs = prs.filter((p) => p.state !== 'closed' && releaseVersionOf(p) && (!latest || cmp(releaseVersionOf(p)!, latest) > 0))
    .sort((a, b) => b.number - a.number)
  const relPR = relPRs[0]

  const latestRun = latest ? runOf(latest) : undefined
  const tagUnderWay = !!latest && !!latestRun && (latestRun.state === 'running' || latestRun.state === 'fail' || !relOf(latest))
  const pending = (u?.count ?? 0) > 0 || merged > 0

  let phase: ReleaseStatus['phase']
  let version: string | undefined
  let bump: ReleaseStatus['bump']
  let why: ReleaseStatus['why']
  if (relPR) {
    phase = 'pre'
    version = releaseVersionOf(relPR)
    bump = bumpBetween(latest, version!)
    const tagName = [lastTag?.name, ...releases.map((r) => r.tag)].find((t) => plainVersion(t) === latest) ?? (latest && `v${latest}`)
    why = whyOf(version, bump, tagName, u, `Named by #${relPR.number}’s title. A feature (an Added changelog entry) makes a minor release, fixes alone a patch.`)
  } else if (tagUnderWay) {
    phase = 'tagged'
    version = latest
    const prev = prevOf(latest)
    bump = bumpBetween(prev?.tag, latest!)
    why = whyOf(version, bump, prev?.tag, undefined, `Against the release before it${prev ? `, ${prev.tag}` : ''}.`)
  } else if (pending) {
    phase = 'pre'
    const tagName = lastTag?.name ?? (latest ? `v${latest}` : undefined)
    const nv = nextVersion(tagName, u)
    version = nv?.version
    bump = nv?.bump
    why = nv?.version ? whyOf(version, bump, tagName, u, nv.title) : undefined
  } else {
    return { phase: 'idle', stages: [], last: lastLine(releases[0]) }
  }

  // A tag under way: its own release pull request, merged, when listed.
  // Found by its title or its head branch (`chore/release-0.191.0`).
  const ownPR = relPR ?? (version ? prs.find((p) => p.state === 'merged' && releaseVersionOf(p) === version) : undefined)
  const stages = stagesOf({ phase, version, relPR: ownPR, cards, merged, u, rel: version ? relOf(version) : undefined, prev: prevOf(version), run: version ? runOf(version) : undefined, tagged: !!version && tags.has(version), checks })
  const current = stages.find((s) => s.state === 'current')?.key
  const last = lastLine(releases.find((r) => plainVersion(r.tag) !== version || phase === 'pre'))
  const read = ownPR && checks?.number === ownPR.number && ownPR.state !== 'merged' ? checks : undefined
  const pr = ownPR ? { number: ownPR.number, merged: ownPR.state === 'merged', ...(read ? { checks: read } : {}) } : undefined
  return { phase, version, bump, why, stages, current, last, pr, ...(u?.via ? { batch: u.via.number } : {}) }
}

interface StageFacts {
  phase: 'pre' | 'tagged'
  version?: string
  relPR?: BranchPR
  cards: readonly BoardCard[]
  merged: number
  u: WorkRepo['unreleased']
  rel?: BoardRelease
  prev?: BoardRelease
  run?: ReleaseCI
  tagged: boolean
  checks?: PRChecksRead
}

type Draft = Omit<ReleaseStage, 'state'> & { state: 'done' | 'todo' | 'unknown' | 'now' }

/** Each stage's state; the first one not done is the current one. */
export function stagesOf(f: StageFacts): ReleaseStage[] {
  const v = f.version ? `v${f.version}` : 'the next version'
  const pr = f.relPR
  const card = pr ? f.cards.find((c) => c.number === pr.number) : undefined
  const prMerged = pr?.state === 'merged'
  const past = f.tagged
  const out: Draft[] = []

  // PRs merged. Entries only on the batch pull request's branch are not
  // merged yet: they wait for it.
  const n = f.merged, e = mergedEntries(f.u), onPR = (f.u?.count ?? 0) - e
  out.push(n > 0 || e > 0 || past || !!pr
    ? { key: 'merged', text: n > 0 ? `${n} merged` : e > 0 ? plural(e, 'entry', 'entries') : 'merged', state: 'done', tone: 'ok', title: n > 0 ? `${plural(n, 'pull request')} merged since the last tag.` : e > 0 ? `${plural(e, 'changelog entry', 'changelog entries')} waiting for a release.` : 'The work for it is merged.' }
    : { key: 'merged', text: 'merged', state: 'todo', tone: 'faint', title: onPR > 0 && f.u?.via ? `${plural(onPR, 'changelog entry', 'changelog entries')} on #${f.u.via.number}’s branch, waiting for it to merge.` : 'Nothing merged since the last tag yet.' })

  // Its checks: the pull request's own read (the CI section's) over the
  // board card's state, which carries no counts.
  const read = pr && !prMerged && f.checks?.number === pr.number ? f.checks : undefined
  const ci = read?.state ?? card?.ci
  const green = ci === 'pass' || ci === 'none'

  // The release pull request. Open, it is where the release is until it
  // merges (owner, 2026-11-26, translated: the PR step drawn dashed and
  // *Tagged* drawn as current while #1080's checks ran was "not logical"):
  // done once its checks are green would put the release at *Tagged* while
  // nothing tags it yet.
  if (pr) {
    out.push(prMerged
      ? { key: 'pr', text: `#${pr.number}`, state: 'done', tone: 'ok', title: `Release pull request #${pr.number} merged: ${pr.title ?? ''}`.trim() }
      : pr.draft
        ? { key: 'pr', text: `#${pr.number} draft`, state: 'now', tone: 'muted', title: `Release pull request #${pr.number} is a draft: ${pr.title ?? ''}`.trim() }
        : { key: 'pr', text: `#${pr.number}`, state: green && !past ? 'now' : 'done', tone: 'ok', title: `Release pull request #${pr.number} is open${green && !past ? ', waiting to merge' : ''}: ${pr.title ?? ''}`.trim() })
  } else {
    // Tagged, its release pull request merged (or the tag went out without
    // one): done, without a number when none listed says it (2026-11-23: a
    // released 0.191.0 drew its PR step dashed, as not known).
    out.push(past
      ? { key: 'pr', text: 'release PR', state: 'done', tone: 'ok', title: `${v} is tagged, so its release pull request is merged; none of the pull requests listed is it, so its number is not said.` }
      : { key: 'pr', text: 'release PR', state: 'todo', tone: 'faint', title: `No release pull request for ${v} yet (a title like “chore(release): ${f.version ?? 'x.y.z'}”).` })
  }

  // Its CI.
  if (pr && (prMerged || past)) out.push({ key: 'ci', text: 'CI', state: 'done', tone: 'ok', title: `#${pr.number} merged, so its checks let it.` })
  else if (pr) {
    const count = read && read.total ? ` ${read.done}/${read.total}` : ''
    const finished = read && read.total ? ` (${read.done} of ${plural(read.total, 'check')} finished)` : ''
    const failed = read?.failed?.length ? read.failed : card?.failed
    if (ci === 'running') out.push({ key: 'ci', text: `CI${count}`, state: 'now', tone: 'pending', title: `#${pr.number}’s checks are running${finished}.` })
    else if (ci === 'fail' || (!read && card?.why === 'ci')) out.push({ key: 'ci', text: 'CI red', state: 'now', tone: 'fail', title: `#${pr.number}: ${failed?.length ? `failed: ${failed.join(', ')}` : 'a check failed'}.` })
    else if (ci === 'no_runner') out.push({ key: 'ci', text: 'CI', state: 'now', tone: 'norunner', title: `#${pr.number}: none of its checks failed, but GitHub gave a job no machine, so its code was not tested; re-run it.` })
    else if (green) out.push({ key: 'ci', text: 'CI', state: 'done', tone: 'ok', title: ci === 'pass' ? `#${pr.number}’s checks passed.` : `#${pr.number} has no checks.` })
    // Not read yet (a pull request just opened, or past the newest the
    // board reads): the step it is at, said as being read — never *not
    // read*, and never a later step drawn as current in its place.
    else out.push({ key: 'ci', text: 'CI', state: 'now', tone: 'muted', title: `Reading #${pr.number}’s checks: none read yet. They show here once the CI section or the Pipeline reads them.` })
  } else {
    out.push(past
      ? { key: 'ci', text: 'CI', state: 'done', tone: 'ok', title: `${v} is tagged, so the checks that let its release pull request merge passed.` }
      : { key: 'ci', text: 'CI', state: 'todo', tone: 'faint', title: 'The release pull request’s checks.' })
  }

  // The tag.
  out.push(past
    ? { key: 'tag', text: v, state: 'done', tone: 'ok', title: `${v} is tagged.` }
    : { key: 'tag', text: 'tag', state: 'todo', tone: 'faint', title: pr && !prMerged ? `Waits for #${pr.number} to merge and ${v} to be tagged.` : `${v} is not tagged yet.` })

  // The builds: the tag's release run, and the files on its release.
  const run = f.run
  const jobs = run?.run?.jobs ?? []
  const done = jobs.filter((j) => j.status === 'completed').length
  const total = f.prev?.assets
  const count = f.rel?.assets !== undefined && total ? `${f.rel.assets}/${total}` : jobs.length ? `${done}/${jobs.length}` : ''
  const counted = f.rel?.assets !== undefined && total
    ? `${plural(f.rel.assets, 'file')} on ${v}’s release, of the ${total} ${f.prev!.tag} has.`
    : jobs.length ? `${done} of ${plural(jobs.length, 'job')} of the release run finished.` : ''
  const text = count ? `builds ${count}` : 'builds'
  if (run?.state === 'running') out.push({ key: 'builds', text, state: 'now', tone: 'pending', title: `The release run for ${v} is running. ${counted}`.trim() })
  else if (run?.state === 'fail') {
    const lost = releaseBuildChecks(run, '')
    out.push({ key: 'builds', text, state: 'now', tone: 'fail', title: (lost?.state === 'norunner'
      ? `GitHub gave no machine to ${lost.failed.join(', ')}: ${v} is not finished, and nothing in it failed. ${counted}`
      : `The release run for ${v} failed. ${counted}`).trim() })
  }
  else if (run?.state === 'pass') out.push({ key: 'builds', text: f.rel?.assets !== undefined ? `${plural(f.rel.assets, 'file')}` : 'builds', state: 'done', tone: 'ok', title: `The release run for ${v} passed. ${counted}`.trim() })
  else if (past) out.push({ key: 'builds', text, state: 'unknown', tone: 'faint', title: `Not known: no release run for ${v} read. ${counted}`.trim() })
  else out.push({ key: 'builds', text: 'builds', state: 'todo', tone: 'faint', title: `The release run, once ${v} is tagged.` })

  // Published on GitHub. Out only once the builds are done: the CLI's release
  // goes public while the app builds still attach their files, and a lit Out
  // beside a running Build read as wrong (owner, 2026-12-11, translated: "this
  // is probably not quite correct?").
  const draft = run?.release?.draft
  const public_ = !!(f.rel || (run?.release && !draft))
  const building = run?.state === 'running' || run?.state === 'fail'
  out.push(public_ && !building
    ? { key: 'published', text: 'published', state: 'done', tone: 'ok', title: `${v} is published on GitHub${f.rel?.prerelease ? ' as a pre-release' : ''}.` }
    : { key: 'published', text: 'published', state: 'todo', tone: 'faint', title: public_ ? `${v} is public on GitHub; its builds are still attaching files.` : draft ? `${v}’s release is a draft.` : `No GitHub release for ${v} read yet.` })

  // The site: nothing read says.
  out.push({ key: 'site', text: 'site', state: 'unknown', tone: 'faint', title: 'Not known: Caprock reads nothing of the site’s deploy.' })

  // The first stage not done is where it is.
  const at = out.findIndex((s) => s.state !== 'done' && s.state !== 'unknown')
  return out.map((s, i): ReleaseStage => {
    if (s.state === 'done') return s as ReleaseStage
    if (i === at) return { ...s, state: 'current', tone: s.state === 'todo' ? 'muted' : s.tone } as ReleaseStage
    if (s.state === 'unknown') return { ...s, state: 'todo', unknown: true } as ReleaseStage
    return { ...s, state: 'todo', tone: 'faint' } as ReleaseStage
  })
}

/**
 * The five stages the right panel's strip names (owner, 2026-11-18:
 * `Merged ─ Release PR ─ Tagged ─ ◉ Building ─ Published`): the release
 * pull request and its CI are one stage, the site is left out (nothing read
 * says it). Each keeps the state, tone and hover of what it stands for.
 */
export type StripKey = 'merged' | 'pr' | 'tag' | 'builds' | 'published'
export interface StripStage { key: StripKey; text: string; state: ReleaseStage['state']; tone: ReleaseStage['tone']; title: string; unknown?: boolean }

const STRIP_TEXT: Record<StripKey, string> = { merged: 'Merged', pr: 'Release PR', tag: 'Tagged', builds: 'Building', published: 'Published' }

export function stripStages(s: ReleaseStatus, o: { out?: boolean } = {}): StripStage[] {
  if (!s.stages.length) return s.phase === 'idle' ? idleStrip(s, !!o.out) : []
  const at = (k: ReleaseStageKey) => s.stages.find((x) => x.key === k)
  const one = (key: StripKey, from: ReleaseStage | undefined): StripStage | undefined =>
    from && { key, text: STRIP_TEXT[key], state: from.state, tone: from.tone, title: from.title, unknown: from.unknown }
  // The release PR and its CI: the one that is current speaks, else the
  // first not done, else the PR (both done).
  const pr = at('pr'), ci = at('ci')
  const both = [pr, ci].filter((x): x is ReleaseStage => !!x)
  const lead = both.find((x) => x.state === 'current') ?? both.find((x) => x.state !== 'done') ?? pr
  const prStage = lead && { ...one('pr', lead)!, title: both.map((x) => x.title).join('\n') }
  return [one('merged', at('merged')), prStage, one('tag', at('tag')), one('builds', at('builds')), one('published', at('published'))]
    .filter((x): x is StripStage => !!x)
}

/**
 * The strip with nothing under way (owner, 2026-11-19: the strip is always
 * drawn): the first stage current and dim, the rest to come; within the hour
 * of a release's publishing, every stage done and *Published* marked.
 */
function idleStrip(s: ReleaseStatus, out: boolean): StripStage[] {
  const keys: StripKey[] = ['merged', 'pr', 'tag', 'builds', 'published']
  if (out && s.last) {
    return keys.map((key) => key === 'published'
      ? { key, text: STRIP_TEXT[key], state: 'current', tone: 'ok', title: `${s.last!.tag} is published on GitHub.` }
      : { key, text: STRIP_TEXT[key], state: 'done', tone: 'ok', title: `Done for ${s.last!.tag}.` })
  }
  return keys.map((key, i) => i === 0
    ? { key, text: STRIP_TEXT[key], state: 'current', tone: 'faint', title: 'Nothing merged and no changelog entry waiting since the last release: the next one starts with a merge.' }
    : { key, text: STRIP_TEXT[key], state: 'todo', tone: 'faint', title: 'To come, once there is something to release.' })
}

/**
 * The release status in words, said the same everywhere in the section: the
 * words beside the stage dots, the dots' colour and the folded line
 * (.ai/04-ui.md § Release plan, *The right panel*). One colour language
 * (owner, 2026-11-20, translated: "I stopped understanding what this means
 * … it must be really clear, I must know the status exactly" — a grey
 * *not opened yet* drawn amber read as a release under way):
 *
 * - `idle`, grey: nothing is happening — a person starts the next step
 *   (*Ready to release · not started*), or there is nothing to release;
 * - `active`, blue (`--color-progress`) and pulsing: in progress right now (*Releasing ·
 *   checks 1 of 3 systems*, *Releasing · building 5 of 23 files*);
 * - `waiting`, amber: waiting on something else that is moving (*Waiting
 *   for #949 to merge*);
 * - `fail`, red: stopped, needs action (*Release stopped · checks failed*);
 * - `ok`, green: done (*Released · 5 min ago*).
 *
 * The state comes first in plain words, the detail after it. Never more
 * than was read (rule 6).
 */
export type StatusTone = 'idle' | 'active' | 'waiting' | 'fail' | 'ok'

/** The status's colour as text: the strip's words and the folded line. */
export const STATUS_TEXT: Record<StatusTone, string> = { idle: 'text-fg-muted', active: 'text-progress', waiting: 'text-warn', fail: 'text-danger', ok: 'text-ok' }

/** The current dot's state on hover, by tone: *Release PR: not started*. */
export const TONE_STATE: Record<StatusTone, string> = { idle: 'not started', active: 'in progress', waiting: 'waiting', fail: 'stopped', ok: 'done' }

export interface StageWords {
  key: StripKey
  /** Its place among the five, from 1. */
  index: number
  name: string
  /** The state first: "Ready to release", "Releasing", "Release stopped", "Released", "Waiting for #949 to merge". */
  lead: string
  /** The lead with the version in it, for the folded line: "Ready to release 0.185.1", "Release 0.185.1 stopped". */
  vlead: string
  /** What was read of it: "not started", "checks 1 of 3 systems"; may be empty. */
  detail: string
  /** "lead · detail". */
  text: string
  tone: StatusTone
  /** Its hover when the stage's own title would not explain the words (the OS groups behind *checks 1 of 3 systems*). */
  title?: string
  /** The strip beside the dots says the detail alone, the heading above naming the version (*master checks running · 12 of 17*): the lead with it was cut at the cockpit's width. */
  detailOnly?: boolean
  /**
   * The checks the detail counts, one square each (owner, 2026-11-30): the
   * strip draws *master checks* or *#1080 checks*, the squares, then *19/20*
   * in place of the detail's words, which stay its hover and its name.
   */
  checks?: StageChecks
}

/** The checks behind *master checks running · 19 of 20* or *#1080 checks running · 6 of 16*, as squares. */
export interface StageChecks {
  /**
   * The words before the squares: *master checks*, *#1080 checks*; *master
   * failed* when they failed — *master checks failed* clipped three of twenty
   * squares at the cockpit's 324px.
   */
  lead: string
  jobs: CheckSquare[]
  done: number
  total: number
}

/** The OS groups in the order the hover names them. */
const WORDS_OS: readonly { os: string; label: string }[] = [{ os: 'macos', label: 'macOS' }, { os: 'windows', label: 'Windows' }, { os: 'linux', label: 'Linux' }]

/** How long after a release is published the folded line says it is out, rather than "nothing new". */
export const OUT_RECENT_MS = 3_600_000

/** A pull request in flight that is not the release one: the batch the next release waits for. */
export interface BatchPR {
  number: number
  ci?: 'running' | 'fail' | 'no_runner' | 'pass' | 'none'
  /** The next step it waits for, in a few words (lib/releasenotes viaLine): "merge #949", "wait for CI". */
  next?: string
  /** Where it stands besides its checks, in a few words (viaLine's state): "ready to merge", "needs a rebase", "checks running"; red when it needs someone. */
  state?: { text: string; tone?: 'danger' | 'warn' }
  /** The checks that failed, for the hover: "e2e (headless shell)". */
  failed?: readonly string[]
}

/**
 * The default branch's checks while they run or after they failed, on the
 * commit the next release would ship (owner, 2026-11-23: after a merge the
 * panel said *Ready to release · not started* while master's CI ran, which
 * a release waits for). Read from the default branch's CI the Pipeline
 * keeps (`…/ci/main`); nothing says a release is queued, so nothing here
 * claims one.
 */
export interface MainChecks {
  /** The default branch's name: "master". */
  branch: string
  /** norunner: no job failed, but GitHub gave one or more no machine (CIState `no_runner`). */
  state: 'running' | 'fail' | 'norunner'
  /** Jobs finished and listed, over every workflow's newest run; 0 of 0 while none is listed. */
  done: number
  total: number
  /** The failed jobs' names, at most three; with `norunner`, the jobs GitHub gave no machine. */
  failed: string[]
  /** Every job, run by run in the order listed, for the squares beside the words. */
  jobs: CheckSquare[]
  /** The commit, short. */
  sha?: string
  /** The commit, whole: what the Fix and Re-run beside *master failed* act on (lib/mainfix). */
  head?: string
}

/**
 * The default branch's checks worth saying beside *Ready to release*:
 * running or failed, and of a commit at or after the newest merge
 * (`since`, unix ms) — runs listed from before it are of an older commit,
 * the merge's own not listed yet, and say nothing of it.
 */
export function mainChecks(ci: CIState | undefined, o: { branch?: string; since?: number } = {}): MainChecks | undefined {
  if (!ci || (ci.state !== 'running' && ci.state !== 'fail' && ci.state !== 'no_runner') || !ci.runs.length) return undefined
  const newest = Math.max(...ci.runs.map((r) => r.created_at ?? r.started_at ?? 0))
  if (o.since && newest && newest < o.since) return undefined
  const jobs = ci.runs.flatMap((r) => r.jobs)
  const state = ci.state === 'no_runner' ? 'norunner' : ci.state
  // A job GitHub gave no machine is not a failure (lib/ci ciTone): named
  // apart, as the squares draw it.
  const failed = jobs.filter((j) => ciTone(j) === (state === 'norunner' ? 'norunner' : 'fail')).map((j) => j.name)
  if (state === 'fail' && !failed.length) {
    for (const r of ci.runs) if (r.conclusion === 'failure' || r.conclusion === 'timed_out') failed.push(r.name)
  }
  return {
    branch: o.branch || ci.branch || 'the default branch', state,
    done: jobs.filter((j) => j.status === 'completed').length, total: jobs.length,
    failed: failed.slice(0, 3), sha: ci.head_sha ? ci.head_sha.slice(0, 7) : undefined,
    jobs: jobs.map((j): CheckSquare => {
      const state = ciTone(j)
      return { name: j.name, state, started_at: j.started_at, completed_at: j.completed_at, os: j.os, step: state === 'fail' ? keyStep(j)?.name : undefined, jobId: j.id, url: j.html_url }
    }),
    ...(ci.head_sha ? { head: ci.head_sha } : {}),
  }
}

/**
 * A stopped release build as the Fix and Re-run read it (lib/mainfix):
 * `norunner` when nothing failed but GitHub gave a job no machine, else
 * `fail`; undefined while it runs, passed or was not read.
 */
export function releaseBuildChecks(ci: ReleaseCI | undefined, branch: string): MainChecks | undefined {
  const run = ci?.run
  if (!run || ci.state !== 'fail' || !run.head_sha) return undefined
  const jobs = run.jobs ?? []
  const lost = jobs.filter((j) => ciTone(j) === 'norunner'), broke = jobs.filter((j) => ciTone(j) === 'fail')
  const state = lost.length && !broke.length ? 'norunner' : 'fail'
  return {
    branch, state, done: jobs.filter((j) => j.status === 'completed').length, total: jobs.length,
    failed: (state === 'norunner' ? lost : broke).map((j) => j.name).slice(0, 3),
    jobs: jobs.map((j): CheckSquare => ({ name: j.name, state: ciTone(j), jobId: j.id, url: j.html_url })),
    sha: run.head_sha.slice(0, 7), head: run.head_sha,
  }
}

/** *master checks running · 12 of 17*, *master checks failed*, and its hover. */
function mainWords(m: MainChecks, vv: string): { detail: string; title: string } {
  const on = m.sha ? ` on ${m.sha}` : ''
  if (m.state === 'fail') {
    return { detail: `${m.branch} checks failed`,
      title: `Nothing has started ${vv}: the changes are merged, and ${m.branch}’s checks${on} failed${m.failed.length ? ` (${m.failed.join(', ')})` : ''}.` }
  }
  if (m.state === 'norunner') {
    return { detail: `${m.branch} checks not run`,
      title: `Nothing has started ${vv}: the changes are merged, and GitHub gave ${m.failed.length === 1 ? 'a job' : 'jobs'} of ${m.branch}’s checks${on} no machine${m.failed.length ? ` (${m.failed.join(', ')})` : ''}: the code was not tested. Re-run ${m.failed.length === 1 ? 'it' : 'them'}.` }
  }
  return { detail: `${m.branch} checks running${m.total ? ` · ${m.done} of ${m.total}` : ''}`,
    title: `Nothing has started ${vv} yet: the changes are merged, and ${m.branch}’s checks${on} are running${m.total ? ` (${m.done} of ${m.total} jobs finished)` : ''}. Nothing read says whether a release is queued.` }
}

export function stageWords(s: ReleaseStatus, strip: readonly StripStage[], o: { cards?: readonly BoardCard[]; out?: boolean; now: number; batch?: BatchPR; main?: MainChecks }): StageWords | undefined {
  const v = s.version
  const vv = v ? `v${v}` : 'the next version'
  let i = strip.findIndex((x) => x.state === 'current')
  const say = (tone: StatusTone, lead: string, vlead: string, detail: string, title?: string): StageWords => {
    const x = strip[i]!
    return { key: x.key, index: i + 1, name: x.text, lead, vlead, detail, text: detail ? `${lead} · ${detail}` : lead, tone, ...(title ? { title } : {}) }
  }
  const lastV = plainVersion(s.last?.tag) ?? s.last?.tag
  if (i < 0) {
    for (let j = strip.length - 1; j >= 0; j--) if (strip[j]!.state === 'done') { i = j; break }
    if (i < 0) return undefined
    return say('ok', 'Released', v ? `${v} released` : 'Released', '')
  }
  const x = strip[i]!
  const at = (k: ReleaseStageKey) => s.stages.find((y) => y.key === k)
  if (s.phase === 'idle') {
    if (x.key === 'published' && o.out && s.last) return say('ok', 'Released', `${lastV} released`, agoText(o.now - s.last.at))
    return say('idle', 'Nothing new', 'Nothing new', '')
  }
  const ready = v ? `Ready to release ${v}` : 'Ready to release'
  const releasing = v ? `Releasing ${v}` : 'Releasing'
  const stopped = v ? `Release ${v} stopped` : 'Release stopped'
  switch (x.key) {
    case 'merged': {
      // Every entry on the batch pull request's branch: the release waits for it.
      const n = o.batch?.number ?? s.batch
      const lead = n ? `Waiting for #${n} to merge` : 'Waiting for the batch PR to merge'
      // Beside the dots the batch's own state follows its number, once
      // (owner, 2026-11-20, translated: the via line and these words both
      // said #977 and CI red): *Waiting for #977 · CI red*, *… · ready to
      // merge*; the failed checks by name on hover. The folded line keeps
      // *to merge* (vlead): there nothing else names the step.
      const short = n ? `Waiting for #${n}` : lead
      const b = o.batch && o.batch.number === n ? o.batch : undefined
      const card = n ? o.cards?.find((c) => c.number === n) : undefined
      const ci = o.batch?.ci ?? card?.ci
      const failed = b?.failed ?? card?.failed ?? []
      if (ci === 'fail') {
        return say('fail', short, lead, 'CI red', `${x.title}\n${failed.length ? `Failed: ${failed.join(', ')}.` : 'Its checks failed.'} It cannot merge until they pass.`)
      }
      if (b?.state) return say(b.state.tone === 'danger' ? 'fail' : 'waiting', short, lead, b.state.text, `${x.title}\n#${n}: ${b.state.text}.`)
      return say('waiting', lead, lead, '')
    }
    case 'pr': {
      if (!s.pr) {
        if (o.main) {
          // The version alone leads the folded line: *Ready to release
          // 0.190.1* left no room for the checks at the cockpit's width.
          const m = mainWords(o.main, vv)
          const jobs = o.main.jobs
          const lead = o.main.state === 'fail' ? `${o.main.branch} failed` : o.main.state === 'norunner' ? `${o.main.branch} not run` : `${o.main.branch} checks`
          const checks = jobs.length ? { checks: { lead, jobs, done: o.main.done, total: o.main.total } } : {}
          return { ...say(o.main.state === 'fail' ? 'fail' : 'waiting', 'Ready to release', v ?? 'Next release', m.detail, m.title), detailOnly: true, ...checks }
        }
        return say('idle', 'Ready to release', ready, 'not started',
          `Nothing is running. The changes are merged; ${vv} starts when someone opens its release pull request (a title like “chore(release): ${v ?? 'x.y.z'}”).`)
      }
      const n = s.pr.number
      const pr = at('pr')
      if (pr?.state === 'current' && pr.tone === 'muted') return say('idle', 'Ready to release', ready, `#${n} is a draft`, `Release pull request #${n} is a draft: nothing runs until someone marks it ready.`)
      const ci = at('ci')
      const os = o.cards?.find((c) => c.number === n)?.os ?? []
      const read = s.pr.checks
      if (ci?.tone === 'fail') {
        const failed = WORDS_OS.filter((w) => os.some((y) => y.os === w.os && y.state === 'fail')).map((w) => w.label)
        return say('fail', 'Release stopped', stopped, `checks failed${failed.length ? ` on ${failed.join(', ')}` : ''}`, `Release pull request ${ci.title}`)
      }
      if (ci?.tone === 'pending') {
        // Its own checks read: the pull request named and its checks
        // counted as the CI section counts them (owner, 2026-11-26:
        // *#1080 checks running · 6 of 16*), the systems on hover.
        const names = WORDS_OS.filter((w) => os.some((y) => y.os === w.os)).map((w) => w.label).join(', ')
        const passed = os.filter((y) => y.state === 'pass').length
        const sys = os.length ? `\n${passed} of ${os.length} ${os.length === 1 ? 'system' : 'systems'} (${names}) passed.` : ''
        if (read?.total) {
          const w = say('active', 'Releasing', releasing, `#${n} checks running · ${read.done} of ${read.total}`, `Release pull request ${ci.title}${sys}`)
          return read.jobs?.length ? { ...w, checks: { lead: `#${n} checks`, jobs: read.jobs, done: read.done, total: read.total } } : w
        }
        if (!os.length) return say('active', 'Releasing', releasing, 'checks running', `Release pull request ${ci.title}`)
        // Owner, 2026-11-19: a bare *CI 1/3* read like a count of checks; it counts operating systems.
        const title = `Release pull request #${n}: ${passed} of ${os.length} ${os.length === 1 ? 'system' : 'systems'} (${names}) passed${passed < os.length ? '; the rest are running' : ''}.`
        return say('active', 'Releasing', releasing, `checks ${passed} of ${os.length} ${os.length === 1 ? 'system' : 'systems'}`, title)
      }
      if (ci?.tone === 'norunner') return say('waiting', 'Release PR open', v ? `${v} release PR open` : 'Release PR open', `#${n} · a job not run`, `Release pull request ${ci.title}`)
      if (ci?.state === 'done') {
        return say('idle', 'Ready to merge', v ? `${v} ready to merge` : 'Ready to merge', `#${n} ${/no checks/.test(ci.title) ? 'has no checks' : 'checks passed'}`,
          `Nothing is running: release pull request #${n} waits for someone to merge it, then ${vv} to be tagged.`)
      }
      if (ci?.state === 'current') return say('idle', 'Release PR open', v ? `${v} release PR open` : 'Release PR open', `#${n} · reading checks…`, `Release pull request ${ci.title}`)
      return say('idle', 'Ready to release', ready, `#${n} open`)
    }
    case 'tag': {
      if (s.pr && !s.pr.merged) {
        const ci = at('ci')
        if (ci?.state === 'done') return say('idle', 'Ready to merge', v ? `${v} ready to merge` : 'Ready to merge', `#${s.pr.number} ${/no checks/.test(ci.title) ? 'has no checks' : 'checks passed'}`,
          `Nothing is running: release pull request #${s.pr.number} waits for someone to merge it, then ${vv} to be tagged.`)
        return say('idle', 'Release PR open', v ? `${v} release PR open` : 'Release PR open', `#${s.pr.number} · reading checks…`)
      }
      return say('idle', 'Not tagged yet', v ? `${v} not tagged yet` : 'Not tagged yet', s.pr ? `#${s.pr.number} merged` : '',
        `Nothing is running: ${vv} is not tagged yet${s.pr ? `, though release pull request #${s.pr.number} merged` : ''}. Its release builds once the tag is pushed.`)
    }
    case 'builds': {
      const b = at('builds')
      const m = b && /(\d+)\/(\d+)/.exec(b.text)
      const count = m ? `${m[1]} of ${m[2]} ${/ files? on /.test(b!.title) ? 'files' : 'jobs'}` : ''
      if (x.tone === 'fail') {
        const why = /^GitHub gave no machine/.test(x.title) ? 'no machine from GitHub' : 'build failed'
        return say('fail', 'Release stopped', stopped, count ? `${why} at ${count}` : why)
      }
      if (b?.tone === 'pending') return say('active', 'Releasing', releasing, count ? `building ${count}` : 'building apps')
      return say('idle', 'Not built yet', v ? `${v} not built yet` : 'Not built yet', '')
    }
    case 'published':
      if (/a draft\./.test(x.title)) return say('fail', 'Release stopped', stopped, 'draft only, not public', `${x.title} Nobody can download it until it is published.`)
      if (at('builds')?.state === 'done') return say('active', 'Releasing', releasing, 'publishing')
      return say('idle', 'Not released yet', v ? `${v} not released yet` : 'Not released yet', 'no build read')
  }
}

export interface ReleaseFold {
  /** Which line it is: from the status words' tone, or nothing new / just out. */
  kind: 'idle' | 'out' | 'ready' | 'waiting' | 'releasing' | 'stopped'
  text: string
  title: string
  tone: StatusTone
  /**
   * What agents spent on the release just out (kind 'out' only), from the
   * Pipeline's releases: only when that release is listed and a cost above
   * zero was recorded, never a $0 standing for "not recorded". It is the
   * text's third part: *0.193.0 released · 4 min ago · $17.25*. `prs` is
   * how many pull requests the figure covers (0 when none are listed), for
   * the unfolded heading's *$17.25 on 3 pull requests*.
   */
  cost?: { text: string; title: string; prs: number }
  /** The release just out (kind 'out' only): its version and age as the text says them, *0.193.0* and *4 min ago*. */
  out?: { version: string; ago: string }
}

/**
 * The agent cost of the release with this tag as the folded line says it
 * (releaseFold): nothing unless the release is listed and a cost above zero
 * was recorded. The figure as a Pipeline card says it (costText); its hover
 * names the pull requests (the release's own among them) and the sessions.
 */
export function releaseCost(tag: string, releases: readonly BoardRelease[] | undefined): ReleaseFold['cost'] {
  const v = plainVersion(tag) ?? tag
  const r = releases?.find((x) => x.tag === tag || (plainVersion(x.tag) ?? x.tag) === v)
  if (!r || !(r.cost_usd > 0)) return undefined
  const text = costText({ cost_usd: r.cost_usd, sessions: r.sessions, live: 0, agents: [] })
  if (!text) return undefined
  const n = r.prs.length
  const prs = n > 0 ? `${n} pull request${n === 1 ? '' : 's'}` : ''
  const sessions = r.sessions > 0 ? `${r.sessions} session${r.sessions === 1 ? '' : 's'}` : ''
  const on = prs ? ` on ${[prs, sessions].filter(Boolean).join(', ')}` : sessions ? ` in ${sessions}` : ''
  const partial = r.partial ? '\nIt may be partial: the pull requests listed may not reach back to the release before it.' : ''
  return { text, title: `$${r.cost_usd.toFixed(2)} agents spent${on}${partial}\n${AGENT_COST_NOTE}`, prs: n }
}

/** "5 min ago", one unit, as the CI line says its age. */
export function agoText(ms: number): string {
  if (ms < 60_000) return 'now'
  if (ms < 3_600_000) return `${Math.floor(ms / 60_000)} min ago`
  if (ms < 86_400_000) return `${Math.floor(ms / 3_600_000)} h ago`
  return `${Math.floor(ms / 86_400_000)} d ago`
}

function batchWord(b: BatchPR | undefined): string {
  if (!b) return ''
  const w = b.ci === 'pass' ? 'green' : b.ci === 'fail' ? 'CI red' : b.ci === 'no_runner' ? 'a job not run' : b.ci === 'running' ? 'CI running' : 'open'
  return ` · PR #${b.number} ${w}`
}

const FOLD_KIND: Record<StatusTone, ReleaseFold['kind']> = { idle: 'ready', active: 'releasing', waiting: 'waiting', fail: 'stopped', ok: 'out' }

/**
 * The folded Release section's one line: the same words and colour as the
 * words beside the stage dots (stageWords), with the version in the lead
 * (.ai/04-ui.md § Release plan, *The right panel*). Never a guess: a count,
 * a check state or a time only where read.
 *
 * - *Nothing new since v0.182.4*, grey; *0.183.0 released · 5 min ago*,
 *   green, within OUT_RECENT_MS of its publishing, with what agents spent
 *   on it where that was recorded (*0.183.0 released · 5 min ago · $17.25*,
 *   releaseCost; owner, 2026-11-24, variant A: the version drawn as a green
 *   pill that bursts once);
 * - *Ready to release 0.183.1 · not started · 2 changes*, grey; with open
 *   pull requests queued that raise the version (`o.next`, nextHint), the
 *   version they make, as the unfolded heading says it, and *Ready to
 *   release 0.184.0 · waits for #951* in place of *not started*;
 * - *Waiting for #949 to merge · 0.183.1 · 2 changes*, amber (red with
 *   *CI red*; *· ready to merge*, *· checks running* when its state was read);
 * - *0.197.0 release PR open · #1080 · reading checks…*, grey, while the
 *   release pull request's checks are not read yet;
 * - *Releasing 0.197.0 · #1080 checks running · 6 of 16* where its own
 *   checks were read (`ReleaseStatusInput.checks`),
 *   *Releasing 0.183.0 · checks 1 of 3 systems*, *Releasing 0.183.0 ·
 *   building 12 of 23 files*, accent;
 * - *Release 0.183.0 stopped · checks failed*, *… · build failed*, *… ·
 *   draft only, not public*, red.
 */
export function releaseFold(s: ReleaseStatus, o: { waiting: number; batch?: BatchPR; lastTag?: string; now: number; cards?: readonly BoardCard[]; main?: MainChecks; releases?: readonly BoardRelease[]; next?: NextHint }): ReleaseFold {
  if (s.phase === 'idle') {
    const last = s.last
    if (last && o.now - last.at < OUT_RECENT_MS) {
      const ago = agoText(o.now - last.at)
      const cost = releaseCost(last.tag, o.releases)
      const version = plainVersion(last.tag) ?? last.tag
      return {
        kind: 'out', out: { version, ago }, text: `${version} released · ${ago}${cost ? ` · ${cost.text}` : ''}${batchWord(o.batch)}`,
        title: `${last.tag} was published on GitHub ${ago}.${cost ? `\n${cost.title}` : ''}`, tone: 'ok', ...(cost ? { cost } : {}),
      }
    }
    const tag = o.lastTag ?? last?.tag
    return { kind: 'idle', text: `${tag ? `Nothing new since ${tag}` : 'Nothing new'}${batchWord(o.batch)}`, title: tag ? `Nothing merged and no changelog entry waiting since ${tag}.` : 'Nothing merged and no changelog entry waiting.', tone: 'idle' }
  }
  const strip = stripStages(s)
  // The version the open pull requests queued for the release would make,
  // as the unfolded heading says it (owner, 2026-11-25: folded and unfolded
  // must not name two numbers). Nothing queued, the default branch's.
  const next = o.next
  const sv = next ? { ...s, version: next.version, bump: next.bump } : s
  const w = stageWords(sv, strip, { cards: o.cards, now: o.now, batch: o.batch, main: o.main })
  const n = o.waiting
  const changes = n > 0 ? `${n} ${n === 1 ? 'change' : 'changes'}` : ''
  const stage = w ? strip[w.index - 1] : undefined
  const why = [next ? `${next.title}\n${next.sub}.` : '', s.why?.title ?? 'No version is predicted: no changelog entry of a known kind was read.'].filter(Boolean).join('\n')
  if (!w) return { kind: 'ready', text: [sv.version ?? 'Next release', changes].filter(Boolean).join(' · '), title: why, tone: 'idle' }
  const title = [w.title ?? stage?.title, why].filter(Boolean).join('\n')
  // Waiting for the batch: the version and the changes after the batch's own words.
  // Its state only when it stops the release (*CI red*, *needs a rebase*):
  // *Waiting for #949 to merge · ready to merge* would say merge twice.
  if (w.key === 'merged') return { kind: FOLD_KIND[w.tone], text: [w.vlead, w.tone === 'fail' ? w.detail : '', sv.version, changes].filter(Boolean).join(' · '), title, tone: w.tone }
  const ready = w.key === 'pr' && !s.pr
  // Nothing started and pull requests queued: what it waits for in place
  // of *not started*, *Ready to release 0.197.0 · waits for #1072*.
  if (ready && next && w.detail === 'not started') {
    return { kind: FOLD_KIND[w.tone], text: `${[w.vlead, next.waits].join(' · ')}${batchWord(o.batch)}`, title, tone: w.tone }
  }
  const parts = [w.vlead, w.detail, ready ? changes : ''].filter(Boolean).join(' · ')
  return { kind: FOLD_KIND[w.tone], text: `${parts}${ready ? batchWord(o.batch) : ''}`, title, tone: w.tone }
}

/**
 * A tag newer than every published release: its release is under way (or
 * stuck), so the right panel reads the release run while it is.
 */
export function tagUnpublished(lastTag: string | undefined, releases: readonly BoardRelease[]): boolean {
  const v = plainVersion(lastTag)
  if (!v) return false
  return releases.every((r) => { const p = plainVersion(r.tag); return !p || cmp(v, p) > 0 })
}
