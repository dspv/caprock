/**
 * Setting a linked computer up from this one (issue #1088; the owner's pick
 * of 2026-11-26, variant A: *checklist on the computer page*).
 *
 * The owner walked to his Windows PC that day to accept Claude Code's bypass
 * warning, install Node.js and the GitHub CLI, sign the CLI in, and turn on
 * Claude in Chrome. The computer's page now lists every step, each run there
 * when it is clicked — never by itself:
 *
 * - Git and the agents switched on there, from its own checklist
 *   (`GET /v1/setup`, ADR-099), with the same commands;
 * - Node.js, the GitHub CLI, its sign-in, the bypass warning and Claude in
 *   Chrome on by default, from the same report's `tools`;
 * - two steps only its own screen can do — the Chrome extension and site
 *   sign-ins — marked done there by hand and kept on this computer
 *   (`PATCH /v1/machines/<id>` `setup_done`).
 *
 * A step with a command runs in a shell there (`POST /v1/setup/run`); its
 * state, last line and, for the GitHub sign-in, the one-time code come from
 * `GET /v1/setup/runs`. The command is always that computer's own, never
 * sent from here.
 *
 * Since 2026-11-29 (owner: "everything should happen by itself; fewer clicks
 * is a better experience", translated; ADR-113) the page runs every step it
 * can by itself — installs, Claude in Chrome's setting, and, while Settings →
 * Computers → *Bring my Git and GitHub/GitLab sign-ins* is on, this
 * computer's Git name and email and its GitHub and GitLab sign-ins
 * (`POST /v1/machines/<id>/carry`, `auto`) and then an SSH key there. What
 * only the person can do — an agent's sign-in, Claude Code's bypass warning,
 * GitHub's device code when this computer has no sign-in to bring — is the
 * short *Needs you* list.
 */
import { ApiError } from './api'
import { machineBase, type JoinStep } from './machines'
import { shownItems, stepWord, type SetupReport } from './setup'
import { failedText, gitWait, OWN_WAITS, plainLine, runningText, SETTLE_MS, toolWait, waitsText } from './setupstatus'
import { CLOUD_LINE, COPY_LABEL, TERMINAL_LINE, isCopy, type CloudOffer, type CopyWhat, type SignInThere, type TerminalOffer } from './carrycopy'

/** A step run there (`GET /v1/setup/runs`). */
export interface SetupRun {
  /** `node`, `gh`, `gh_auth`, `glab`, `glab_auth`, `git`, or `agent:<id>`. */
  key: string
  step: string
  agent?: string
  /** The shell it runs in there: *Show output* opens it. */
  shell: string
  state: 'running' | 'finished'
  line?: string
  /** The GitHub CLI's or Codex's one-time code, while its sign-in waits for it. */
  code?: string
  /** The sign-in page an agent's sign-in printed there, https only. */
  url?: string
  /** Why Codex's sign-in by code fell back to its browser sign-in, in a sentence. */
  note?: string
  started_at: number
  /** An agent row's step when it started (install, path, signin). */
  stage?: string
  /** When it was seen to end. */
  finished_at?: number
}

/** A host a forge's CLI is signed in to, and as whom. */
export interface ForgeHost { host: string; user?: string }

/** What this computer has to bring (`GET /v1/machines/<id>/carry`). Never a token. */
export interface CarryOffer {
  git?: { name: string; email: string }
  github?: ForgeHost
  gitlab: ForgeHost[]
  /** ADR-129: this computer's terminal and cloud CLI profiles, names only. */
  terminal?: TerminalOffer
  cloud?: CloudOffer[]
  sign_in_there?: SignInThere[]
}

/** One item brought there, as this computer keeps it. */
export interface CarrySent {
  what: CarryWhat
  host?: string
  detail: string
  at: number
  /** Signed out there by *Remove from <name>*: never brought again by itself. */
  removed?: number
  /** An automatic try's failure: not tried again by itself. */
  error?: string
}

export type CarryWhat = 'git' | 'github' | 'gitlab' | 'ssh_key' | CopyWhat

export interface CarryState {
  /** The Settings switch: bring them by themselves. */
  auto: boolean
  offer: CarryOffer
  sent: CarrySent[]
}

/** The steps that need its own screen (Machine.setup_done). */
export const SCREEN_STEPS = ['chrome_extension', 'site_sign_ins'] as const
export type ScreenStep = (typeof SCREEN_STEPS)[number]

export type StepMark = 'done' | 'todo' | 'running'

export type StepAction =
  /** POST /v1/setup/run with this step (and agent). */
  | { kind: 'run'; step: string; agent?: string; word: string; signin?: boolean }
  /** Claude Code's warning, read and accepted here (POST /v1/claude/bypass-consent there). */
  | { kind: 'bypass' }
  /** Claude in Chrome's "Enabled by default" (POST /v1/setup/run chrome_default). */
  | { kind: 'chrome' }
  /** Done on its own screen: marked here by hand. */
  | { kind: 'mark'; step: ScreenStep }
  /** Brought from this computer (POST /v1/machines/<id>/carry). */
  | { kind: 'carry'; what: CarryWhat; host?: string; word: string }
  /** Files copied from this computer, on a click only (ADR-129): the terminal, or each cloud CLI's profiles. */
  | { kind: 'copy'; whats: CopyWhat[]; word: string }

/**
 * Who does a step: `auto`, the page by itself; `you`, only the person (an
 * agent's sign-in, the bypass warning, a device code); `click`, on its
 * button (a sign-in to bring while bringing them by themselves is off).
 */
export type StepWho = 'auto' | 'you' | 'click'

export interface RemoteStep {
  key: string
  label: string
  detail: string
  mark: StepMark
  action?: StepAction
  /** Needs the computer's own screen (the amber sub-list). */
  screen?: boolean
  run?: SetupRun
  who: StepWho
  /** Not counted, and behind *More*: GitLab when this computer has none, the SSH key with nothing to add it to. */
  optional?: boolean
  /** Steps that must be done before the page runs this one by itself. */
  after?: string[]
  /** What was brought for it, and how that went. */
  sent?: CarrySent
  /**
   * What it waits for (lib/setupstatus `Wait`): the Command Line Tools,
   * Homebrew, or a step it runs after. Grey, no button, never in *Needs
   * you*: it runs by itself once that is there.
   */
  waits?: string
  /** An agent row's step (install, path, signin): a run started at another stage is not this one's. */
  stage?: string
  /** The key's setup tried it and it failed, in plain words (JoinStep.detail): offered again with Run again. */
  planFailed?: string
  /** A step only the key's setup has (a clone, a second GitLab host): shown, never run from the page. */
  fromPlan?: boolean
}

/** The entry for an item brought there, if any. */
export function sentFor(c: CarryState | undefined, what: CarryWhat, host?: string): CarrySent | undefined {
  return c?.sent.find((x) => x.what === what && (x.host ?? '') === (host ?? (what === 'github' ? 'github.com' : '')))
}

/** Brought, and still there. */
const broughtOK = (x: CarrySent | undefined) => !!x && !x.error && !x.removed

/**
 * Every step, in the order the page lists them, from the computer's report,
 * the runs started there, the steps marked done by hand, and what this
 * computer has to bring. `runs` and `carry` may be absent (the sidebar counts
 * without them).
 */
export function remoteSteps(rep: SetupReport | undefined, done: readonly string[] = [], runs: readonly SetupRun[] = [], carry?: CarryState): RemoteStep[] {
  if (!rep) return []
  const byKey = new Map(runs.map((r) => [r.key, r] as const))
  const out: RemoteStep[] = []
  const add = (s: RemoteStep) => {
    const run = byKey.get(s.key)
    // A finished install says nothing of the PATH step after it: the owner's
    // new Mac showed Claude Code "Finished, but not done yet" for an install
    // that worked, and the PATH step never ran (2026-12-17).
    const sameStage = !run?.stage || !s.stage || run.stage === s.stage
    if (run && s.mark !== 'done' && sameStage) {
      s.run = run
      if (run.state === 'running') s.mark = 'running'
    }
    out.push(s)
  }
  const bring = carry?.auto ? 'auto' : 'click'
  for (const it of shownItems(rep)) {
    if (it.key !== 'git') continue
    const ok = it.state === 'ok' || it.state === 'not_needed'
    const waits = gitWait(rep, byKey.get('git')?.line)
    add({ key: 'git', label: 'Git', detail: waits ? waitsText(waits) : it.detail, mark: ok ? 'done' : 'todo', who: it.command || ok || waits ? 'auto' : 'you', waits,
      action: !ok && it.command && !waits ? { kind: 'run', step: 'git', word: 'Install' } : undefined })
  }
  const tools = rep.tools ?? []
  const hasNode = tools.some((t) => t.id === 'node')
  for (const a of rep.agents ?? []) {
    if (!a.on) continue
    // A sign-in Caprock cannot read (Codex in the keyring) holds nothing up,
    // but is still offered behind More: it may be no sign-in at all (a
    // Codex just installed there, 2026-12-10).
    const signin = a.step === 'signin'
    const unsure = a.state === 'unknown' && signin && !!a.command
    const ok = !unsure && (a.state === 'ok' || a.state === 'unknown' || a.state === 'not_needed')
    // Installed where Caprock starts it, its folder not yet on the PATH a
    // terminal gets: the next step, run by itself, not a failed install.
    const path = !ok && a.step === 'path'
    add({
      key: `agent:${a.id}`,
      label: unsure ? `Sign in to ${a.label}` : a.label,
      detail: path ? 'Installed. Next its folder goes on the PATH there, so terminals find it.' : a.detail,
      stage: a.step,
      mark: ok ? 'done' : 'todo',
      who: signin || (!ok && !a.command) ? 'you' : 'auto',
      optional: unsure || undefined,
      // An install with npm waits for Node.js; Codex's own build does not.
      after: signin || !hasNode || !/\bnpm\b/.test(a.command ?? '') ? undefined : ['node'],
      action: !ok && a.command ? { kind: 'run', step: 'agent', agent: a.id, word: stepWord(a.step, a.action), signin } : undefined,
    })
  }
  // A Caprock there from before bringing sign-ins lists no git_identity
  // row, and could not take one: its GitHub sign-in stays the device code.
  const offer = tools.some((t) => t.id === 'git_identity') ? carry?.offer : undefined
  const gitlabHere = (offer?.gitlab.length ?? 0) > 0
  for (const t of tools) {
    const ok = t.state === 'ok' || t.state === 'not_needed'
    const mark: StepMark = ok ? 'done' : 'todo'
    const waits = toolWait(t)
    const install = (opt?: boolean): RemoteStep => ({
      key: t.id, label: t.label, detail: waits ? waitsText(waits) : t.detail, mark, optional: opt, waits,
      who: !ok && !t.command && !waits ? 'you' : 'auto',
      action: !ok && t.command ? { kind: 'run', step: t.id, word: 'Install' } : undefined,
    })
    switch (t.id) {
      case 'gh_auth': {
        if (offer?.github && !ok) {
          const sent = sentFor(carry, 'github')
          const user = offer.github.user ? ` as ${offer.github.user}` : ''
          add({ key: t.id, label: 'GitHub sign-in', detail: `This computer's: signed in${user}. Brought there through your link.`, mark: broughtOK(sent) ? 'done' : mark, who: bring, after: ['gh'], sent,
            action: { kind: 'carry', what: 'github', word: 'Bring from here' } })
        } else {
          add({ key: t.id, label: t.label, detail: waits ? waitsText(waits) : t.detail, mark, who: waits ? 'auto' : 'you', waits,
            action: !ok && t.command ? { kind: 'run', step: t.id, word: 'Sign in' } : undefined })
        }
        break
      }
      case 'git_identity': {
        if (offer?.git && !ok) {
          add({ key: t.id, label: t.label, detail: `${offer.git.name} <${offer.git.email}>, from this computer's Git.`, mark: broughtOK(sentFor(carry, 'git')) ? 'done' : mark, who: bring, after: ['git'], sent: sentFor(carry, 'git'),
            action: { kind: 'carry', what: 'git', word: 'Use mine' } })
        } else {
          add({ key: t.id, label: t.label, detail: ok ? t.detail : 'Set user.name and user.email in Git on this computer, and they are brought there.', mark, who: 'you', optional: !ok })
        }
        break
      }
      case 'glab':
        add(install(!gitlabHere && !ok))
        break
      // Python (2026-12-10) is a join key's tick, not something every page
      // installs by itself: behind More while missing, on a click.
      case 'python':
        add(install(!ok))
        break
      case 'glab_auth': {
        const h = offer?.gitlab[0]
        if (h && !ok) {
          const user = h.user ? ` as ${h.user}` : ''
          add({ key: t.id, label: 'GitLab sign-in', detail: `This computer's: ${h.host}${user}. Brought there through your link.`, mark: broughtOK(sentFor(carry, 'gitlab', h.host)) ? 'done' : mark, who: bring, after: ['glab'], sent: sentFor(carry, 'gitlab', h.host),
            action: { kind: 'carry', what: 'gitlab', host: h.host, word: 'Bring from here' } })
        } else {
          add({ key: t.id, label: t.label, detail: waits ? waitsText(waits) : t.detail, mark, who: 'click', optional: !ok, waits,
            action: !ok && t.command ? { kind: 'run', step: t.id, word: 'Sign in', signin: true } : undefined })
        }
        break
      }
      case 'ssh_key': {
        // Made and added by itself once a sign-in was brought there.
        const forge = broughtOK(sentFor(carry, 'github')) || (offer?.gitlab ?? []).some((h) => broughtOK(sentFor(carry, 'gitlab', h.host)))
        add({ key: t.id, label: t.label, detail: t.detail, mark, who: forge && carry?.auto ? 'auto' : 'click', optional: !forge && !ok,
          after: forge ? ['gh_auth'] : undefined, sent: sentFor(carry, 'ssh_key'),
          action: ok ? undefined : { kind: 'carry', what: 'ssh_key', word: 'Make and add' } })
        break
      }
      case 'bypass':
        add({ key: t.id, label: t.label, detail: t.detail, mark, who: 'you', action: ok ? undefined : { kind: 'bypass' } })
        break
      case 'chrome_default':
        add({ key: t.id, label: t.label, detail: t.detail, mark, who: 'auto', action: ok ? undefined : { kind: 'chrome' } })
        break
      default:
        add(install())
    }
  }
  // The SSH key waits for whichever sign-in was brought.
  const key = out.find((s) => s.key === 'ssh_key')
  if (key?.after && !broughtOK(sentFor(carry, 'github'))) key.after = ['glab_auth']
  // A step whose prerequisite is not done yet waits for it, calmly: never
  // run before it (a sign-in brought before its CLI failed with "gh is not
  // installed here"), never red, never in Needs you.
  const doneKeys = new Set(out.filter((s) => s.mark === 'done').map((s) => s.key))
  const present = new Set(out.map((s) => s.key))
  for (const s of out) {
    if (s.mark === 'done' || s.waits) continue
    const first = (s.after ?? []).find((k) => present.has(k) && !doneKeys.has(k))
    if (first) {
      s.waits = first
      if (s.who === 'you') s.who = 'auto'
      if (!s.sent?.error) s.detail = waitsText(first)
    }
  }
  // ADR-129: the terminal and the cloud CLIs' profiles, only on a click and
  // never counted — behind More until brought, unless a key's plan ticked
  // them (mergePlan counts them then, as rows of the same card). A Windows
  // computer takes no terminal.
  for (const s of copySteps(rep, carry)) add(s)
  // Its own screen: only beside Claude Code there (the bypass row says it is
  // installed), whose Chrome extension and sign-ins they are.
  if (tools.some((t) => t.id === 'bypass')) {
    const marked = (k: ScreenStep) => done.includes(k)
    add({
      key: 'chrome_extension',
      label: 'Chrome extension',
      detail: 'Install Claude in Chrome in Chrome there, from the Chrome Web Store.',
      mark: marked('chrome_extension') ? 'done' : 'todo',
      action: { kind: 'mark', step: 'chrome_extension' },
      screen: true,
      who: 'you',
    })
    add({
      key: 'site_sign_ins',
      label: 'Site sign-ins',
      detail: 'Sign in to the sites agents will use, in Chrome there. Passwords never pass through Caprock.',
      mark: marked('site_sign_ins') ? 'done' : 'todo',
      action: { kind: 'mark', step: 'site_sign_ins' },
      screen: true,
      who: 'you',
    })
  }
  return out
}

/** The two copy rows (ADR-129), for what this computer has. */
export function copySteps(rep: SetupReport, carry?: CarryState): RemoteStep[] {
  const out: RemoteStep[] = []
  const offer = carry?.offer
  const row = (key: string, label: string, detail: string, whats: CopyWhat[]): RemoteStep => {
    const sent = whats.map((w) => sentFor(carry, w))
    const done = sent.every(broughtOK)
    const last = sent.find((x) => x && (x.error || x.removed)) ?? sent.find(Boolean)
    return { key, label, detail, mark: done ? 'done' : 'todo', who: 'click', optional: !done || undefined, sent: last, action: { kind: 'copy', whats, word: 'Bring' } }
  }
  if (offer?.terminal && rep.os !== 'windows') out.push(row('copy:terminal', 'Terminal like this one', TERMINAL_LINE, ['terminal']))
  const cloud = offer?.cloud ?? []
  if (cloud.length) out.push(row('copy:cloud', 'Cloud CLI profiles', CLOUD_LINE, cloud.map((c) => c.provider)))
  return out
}

/**
 * The steps on a computer where only Caprock was to be put (ADR-133): what
 * the page would do by itself elsewhere waits for a click there.
 */
export function byHand(steps: RemoteStep[]): RemoteStep[] {
  return steps.map((s) => (s.who === 'auto' ? { ...s, who: 'click' } : s))
}

/**
 * The step the page runs by itself next: the first one to do, by the page,
 * whose prerequisites are done, not tried already on this page, not one
 * behind *More*, and not an automatic try that failed before (`sent.error`).
 * None while one runs.
 */
export function nextAuto(steps: readonly RemoteStep[], tried: ReadonlySet<string>): RemoteStep | undefined {
  if (steps.some((s) => s.mark === 'running')) return undefined
  const done = new Set(steps.filter((s) => s.mark === 'done').map((s) => s.key))
  const present = new Set(steps.map((s) => s.key))
  return steps.find((s) =>
    s.who === 'auto' && !s.optional && !s.waits && s.mark === 'todo' && s.action && !tried.has(s.key) && (!s.sent?.error || prerequisiteError(s.sent.error)) && !s.sent?.removed &&
    !(s.run?.state === 'finished') &&
    (s.after ?? []).every((k) => !present.has(k) || done.has(k)))
}

/** A join step's row on the page's checklist, or none (a clone, a GitLab host past the first). */
export function planKey(s: Pick<JoinStep, 'id' | 'kind'>): string | undefined {
  if (s.kind === 'tool') return s.id.slice('tool:'.length)
  if (s.id === 'sign_in:git') return 'git_identity'
  if (s.id === 'sign_in:github') return 'gh_auth'
  if (s.id === 'sign_in:ssh_key') return 'ssh_key'
  if (s.kind === 'bypass') return 'bypass'
  // ADR-129: the terminal is its own row; every cloud CLI's profiles share one.
  if (s.kind === 'copy') return s.id === 'copy:terminal' ? 'copy:terminal' : 'copy:cloud'
  return undefined
}

/**
 * The plan's cloud CLI steps (`copy:aws`, `copy:hcloud`, `copy:wrangler`)
 * folded into the one *Cloud CLI profiles* row the card shows, where the
 * first of them stood: failed if one failed, running while one runs, done
 * once every ticked one is, skipped only when all were.
 */
export function foldCloudSteps(plan: readonly JoinStep[]): JoinStep[] {
  const cloud = plan.filter((p) => p.kind === 'copy' && p.id !== 'copy:terminal')
  if (cloud.length === 0) return [...plan]
  const live = cloud.filter((p) => p.state !== 'skipped')
  const failed = live.find((p) => p.state === 'failed')
  const state: JoinStep['state'] = live.length === 0 ? 'skipped'
    : failed ? 'failed'
      : live.some((p) => p.state === 'running') ? 'running'
        : live.every((p) => p.state === 'ok') ? 'ok' : 'pending'
  const waits = state === 'pending' ? live.find((p) => p.state === 'pending' && p.waits)?.waits : undefined
  const one: JoinStep = { id: 'copy:cloud', kind: 'copy', label: 'Cloud CLI profiles', state, detail: failed?.detail, ...(waits ? { waits } : {}) }
  const out: JoinStep[] = []
  for (const p of plan) {
    if (!cloud.includes(p)) out.push(p)
    else if (p === cloud[0]) out.push(one)
  }
  return out
}

/**
 * One list (owner, 2026-12-17: "minimalism"): the key's setup and the page's
 * own checklist feed the same rows, union by step, so the two never differ.
 * A row's live state wins — done there is done — then what the key's setup
 * says of it: running, waiting, or failed (offered again with Run again). A
 * step the plan ticked is counted even where the page would put it behind
 * More (Python); a step only the plan has (a clone, a second GitLab host) is
 * added, shown from the plan, never run from here. Skipped plan steps add
 * nothing. The terminal and cloud CLI profiles ticks (ADR-129) land on the
 * *Terminal like this one* and *Cloud CLI profiles* rows, the clouds as one.
 */
export function mergePlan(steps: readonly RemoteStep[], plan: readonly JoinStep[] | undefined): RemoteStep[] {
  if (!plan?.length) return [...steps]
  const out = steps.map((s) => ({ ...s }))
  const byKey = new Map(out.map((s) => [s.key, s] as const))
  let gitlabTaken = false
  for (const p of foldCloudSteps(plan)) {
    let key = planKey(p)
    if (!key && p.id.startsWith('sign_in:gitlab') && !gitlabTaken) { key = 'glab_auth'; gitlabTaken = true }
    const row = key ? byKey.get(key) : undefined
    if (row) {
      if (p.state !== 'skipped') row.optional = false
      if (row.mark === 'done') continue
      if (p.state === 'ok') row.mark = 'done'
      else if (p.state === 'running') row.mark = 'running'
      else if (p.state === 'pending' && p.waits && !row.waits) { row.waits = p.waits; row.detail = waitsText(p.waits) }
      else if (p.state === 'failed') row.planFailed = p.detail || 'it did not finish'
      continue
    }
    if (p.state === 'skipped') continue
    out.push({
      key: p.id, label: p.label, detail: plainLine(p.detail), who: 'auto', fromPlan: true,
      mark: p.state === 'ok' ? 'done' : p.state === 'running' ? 'running' : 'todo',
      waits: p.state === 'pending' ? p.waits : undefined,
      planFailed: p.state === 'failed' ? p.detail || 'it did not finish' : undefined,
    })
  }
  return out
}

/**
 * The person's own steps on that computer that some counted step waits for,
 * in the order they are done: Apple's Command Line Tools window, then
 * Homebrew. One line each, however many steps wait for it.
 */
export function ownNeeds(steps: readonly RemoteStep[]): ('command_line_tools' | 'homebrew')[] {
  const waiting = new Set(steps.filter((s) => s.mark !== 'done' && !s.optional && s.waits && OWN_WAITS.includes(s.waits)).map((s) => s.waits))
  return (['command_line_tools', 'homebrew'] as const).filter((w) => waiting.has(w))
}

/**
 * The checklist as one ordered path (owner, 2026-12-17: "there must be some
 * order"): *Needs you* (only what the person must do), *Runs by itself* in
 * the order the steps depend on each other, then *Later, on its own screen*
 * and *More*.
 */
export function setupGroups(steps: readonly RemoteStep[]) {
  const counted = steps.filter((s) => !s.screen && !s.optional)
  const needs = counted.filter((s) => s.who === 'you' && !s.waits && s.mark !== 'done')
  const auto = dependencyOrder(counted.filter((s) => !needs.includes(s)))
  return { needs, auto, screen: steps.filter((s) => s.screen), optional: steps.filter((s) => s.optional) }
}

/** Steps with each one after what it waits for or runs after, otherwise in their order. */
export function dependencyOrder(steps: readonly RemoteStep[]): RemoteStep[] {
  const byKey = new Map(steps.map((s) => [s.key, s] as const))
  const depth = new Map<string, number>()
  const of = (s: RemoteStep, seen: Set<string>): number => {
    const known = depth.get(s.key)
    if (known !== undefined) return known
    if (seen.has(s.key)) return 0
    seen.add(s.key)
    const pre = [...(s.after ?? []), ...(s.waits ? [s.waits] : [])].map((k) => byKey.get(k)).filter((p): p is RemoteStep => !!p)
    const d = pre.length ? 1 + Math.max(...pre.map((p) => of(p, seen))) : 0
    depth.set(s.key, d)
    return d
  }
  steps.forEach((s) => of(s, new Set()))
  return steps.map((s, i) => ({ s, i })).sort((a, b) => (depth.get(a.s.key)! - depth.get(b.s.key)!) || a.i - b.i).map((x) => x.s)
}

/** How a step stands, in the words its row shows. */
export interface StepStatus {
  text: string
  running: boolean
  /** Ended for a reason of its own: the only state with *Run again*. */
  failed: boolean
  /** Waits for another step or the person's own step there: grey, no button. */
  waiting: boolean
  /** Its run just ended; that computer may not have caught up yet. */
  checking: boolean
  /** It ran and ended: *Show output* opens what it printed. */
  ran: boolean
}

/**
 * A step's status line: a short plain sentence, never a run's raw output (a
 * shell prompt, an installer's emoji). `pending`: its button was just
 * clicked here.
 */
export function stepStatus(s: RemoteStep, name: string, pending = false, now = Date.now()): StepStatus {
  const run = s.run
  const a = s.action
  const running = s.mark === 'running' || (pending && (a?.kind === 'carry' || a?.kind === 'copy'))
  const waiting = s.mark !== 'done' && !!s.waits && !running
  const ran = s.mark === 'todo' && run?.state === 'finished'
  const checking = ran && !waiting && !!run?.finished_at && now - run.finished_at < SETTLE_MS
  const out = { running, failed: false, waiting, checking, ran }
  if (running) {
    if (run?.code) return { ...out, text: `Enter the code below on ${s.key === 'gh_auth' ? 'GitHub' : 'its sign-in page'}, from this computer.` }
    if (run?.url) return { ...out, text: 'Sign in on the page that opened here, then finish in its terminal there.' }
    if (s.fromPlan && s.key.startsWith('repo:')) return { ...out, text: `Cloning on ${name}…` }
    return { ...out, text: runningText(a?.kind === 'run' || a?.kind === 'carry' || a?.kind === 'copy' ? a.word : '', name) }
  }
  if (waiting) return { ...out, text: waitsText(s.waits!) }
  if (s.mark === 'todo' && s.sent?.error && prerequisiteError(s.sent.error)) return { ...out, text: `Runs again by itself on ${name}…` }
  if (s.mark === 'todo' && s.planFailed && !ran) return { ...out, failed: true, text: `Not done: ${plainLine(s.planFailed)}` }
  if (s.mark === 'todo' && s.sent?.error) return { ...out, failed: true, text: `Not done: ${plainLine(s.sent.error)}` }
  if (ran) return { ...out, failed: !checking, text: failedText(run?.line, s.label, name, checking) }
  return { ...out, text: plainLine(s.detail) }
}

/**
 * Whether an earlier try failed only because what it needs was not there
 * yet (a sign-in brought before its CLI, `git config` before Git): tried
 * again by itself once that is there, not left behind *Run again*.
 */
export function prerequisiteError(e: string): boolean {
  return /not installed here|executable file not found|no developer tools were found|requesting install|there first/i.test(e)
}

/** How many are done, of how many: optional steps are not counted. */
export function stepCounts(steps: readonly RemoteStep[]): { done: number; total: number; left: number } {
  const counted = steps.filter((s) => !s.optional)
  const done = counted.filter((s) => s.mark === 'done').length
  return { done, total: counted.length, left: counted.length - done }
}

/** What needs the person: their own steps there (Command Line Tools, Homebrew), then each *Needs you* row. */
export function setupAsks(steps: readonly RemoteStep[]): number {
  return ownNeeds(steps).length + setupGroups(steps).needs.length
}

/**
 * The sidebar's word for a computer's setup, from the same rows as its card
 * (owner, 2026-12-17): *1 needs you* / *2 need you* while the person has
 * something to do there, *setting up* while only steps that run by
 * themselves are open, nothing once only *Later, on its own screen* or steps
 * waiting for a click are left, or all is done.
 */
export function setupWord(steps: readonly RemoteStep[]): string {
  const asks = setupAsks(steps)
  if (asks > 0) return `${asks} need${asks === 1 ? 's' : ''} you`
  const open = setupGroups(steps).auto.some((s) => s.mark === 'running' || (s.mark !== 'done' && s.who !== 'click'))
  return open ? 'setting up' : ''
}

// The word the open card last said, per computer: the sidebar shows it while
// the card is mounted, so the two read the very same rows.
const said = new Map<string, string>()
const listeners = new Set<() => void>()
/** The card says its word (or undefined when it goes). */
export function saySetupWord(id: string, word: string | undefined) {
  if (word === undefined ? !said.has(id) : said.get(id) === word) return
  if (word === undefined) said.delete(id)
  else said.set(id, word)
  for (const l of listeners) l()
}
export function subscribeSetupWord(l: () => void): () => void {
  listeners.add(l)
  return () => { listeners.delete(l) }
}
export function saidSetupWord(id: string): string | undefined {
  return said.get(id)
}

async function farJSON<T>(id: string, path: string, init?: RequestInit): Promise<T> {
  const write = !!init?.method && init.method !== 'GET'
  const res = await fetch(`${machineBase(id)}${path}`, { ...init, headers: { Accept: 'application/json', ...(write ? { 'Content-Type': 'application/json' } : {}) } })
  if (!res.ok) {
    let body: unknown
    try { body = await res.json() } catch { /* not JSON */ }
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, body)
  }
  return (await res.json()) as T
}

/** GET /v1/setup/runs there; a Caprock there from before them has none. */
export async function fetchRuns(id: string): Promise<SetupRun[]> {
  try {
    return (await farJSON<{ runs?: SetupRun[] }>(id, '/v1/setup/runs')).runs ?? []
  } catch (e) {
    if (e instanceof ApiError && (e.status === 404 || e.status === 405 || e.status === 403)) return []
    throw e
  }
}

/**
 * POST /v1/setup/run there: one step, run there now. `again` signs Codex in
 * once more over a sign-in the checklist reads as done (a daemon from before
 * it answers 409, the step being done).
 */
export function runStep(id: string, step: string, agent?: string, again = false): Promise<SetupRun> {
  return farJSON<SetupRun>(id, '/v1/setup/run', { method: 'POST', body: JSON.stringify(agent ? { step, agent, ...(again ? { again } : {}) } : { step }) })
}

/** Claude in Chrome on by default there; answers its checklist as it now reads. */
export function chromeDefaultOn(id: string): Promise<SetupReport> {
  return farJSON<SetupReport>(id, '/v1/setup/run', { method: 'POST', body: JSON.stringify({ step: 'chrome_default' }) })
}

/** Claude Code's bypass warning, accepted there (#1091). */
export function acceptBypassThere(id: string): Promise<{ accepted: boolean }> {
  return farJSON<{ accepted: boolean }>(id, '/v1/claude/bypass-consent', { method: 'POST', body: '{}' })
}

/** GitHub's device page, where the one-time code is entered. */
export const GITHUB_DEVICE_URL = 'https://github.com/login/device'

/** The words for a step that computer would not run. */
export function runError(e: unknown, name: string): string {
  if (e instanceof ApiError) {
    const b = (e.body ?? {}) as { error?: string; status?: string }
    if (e.status === 404 || e.status === 405 || (e.status === 403 && !b.status)) return `${name} cannot run this from here yet: update Caprock there.`
    if (b.status === 'offline') return `${name} is offline.`
    if (e.status === 504) return `${name} did not answer in time.`
    if (b.error) return `${name}: ${b.error}`
    return `${name} refused it (${e.status}).`
  }
  return e instanceof Error ? e.message : String(e)
}

async function hereJSON<T>(path: string, init?: RequestInit): Promise<T> {
  const write = !!init?.method && init.method !== 'GET'
  const res = await fetch(path, { ...init, headers: { Accept: 'application/json', ...(write ? { 'Content-Type': 'application/json' } : {}) } })
  if (!res.ok) {
    let body: unknown
    try { body = await res.json() } catch { /* not JSON */ }
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, body)
  }
  return (await res.json()) as T
}

/** What this computer can bring to computer `id`, and what it brought. */
export function fetchCarry(id: string): Promise<CarryState> {
  return hereJSON<CarryState>(`/v1/machines/${encodeURIComponent(id)}/carry`).then((c) => ({ ...c, offer: { ...c.offer, gitlab: c.offer?.gitlab ?? [] }, sent: c.sent ?? [] }))
}

/** Brings one item there now; `auto` is the page's own try. */
export function carryTo(id: string, what: CarryWhat, host?: string, auto = false, include?: string[]): Promise<{ sent: CarrySent; skipped?: boolean }> {
  return hereJSON(`/v1/machines/${encodeURIComponent(id)}/carry`, { method: 'POST', body: JSON.stringify({ what, ...(host ? { host } : {}), ...(auto ? { auto } : {}), ...(include?.length ? { include } : {}) }) })
}

/** *Remove from <name>*: that forge's CLI signed out there, or the files a copy wrote put back as they were. */
export function removeCarried(id: string, what: 'github' | 'gitlab' | CopyWhat, host?: string): Promise<{ sent: CarrySent }> {
  return hereJSON(`/v1/machines/${encodeURIComponent(id)}/carry/remove`, { method: 'POST', body: JSON.stringify({ what, ...(host ? { host } : {}) }) })
}

/** The one-line note for an item brought there, or none. */
export function carriedNote(x: CarrySent): string | undefined {
  if (x.error) return undefined
  if (isCopy(x.what)) {
    // The detail names the provider itself ("AWS: 2 profiles (…)").
    if (x.removed) return x.what === 'terminal' ? 'Terminal: put back as it was there' : `${COPY_LABEL[x.what]}: put back as it was there`
    return x.what === 'terminal' ? `Terminal: ${x.detail}` : x.detail
  }
  const what = x.what === 'git' ? 'Git' : x.what === 'github' ? 'GitHub' : x.what === 'gitlab' ? 'GitLab' : 'SSH key'
  if (x.removed) return x.what === 'github' || x.what === 'gitlab' ? `${what}: signed out there` : undefined
  return x.what === 'ssh_key' ? `${what}: ${x.detail}` : `${what}: ${x.detail}, from this computer`
}
