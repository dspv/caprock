/**
 * Continue on another provider at a usage limit (ADR-090): what the limit
 * strip under a terminal says and offers, what Settings → When a limit is
 * reached lists, and the one path every move takes to the workspace — the
 * tab follows the new session and a toast says where it went, with Undo.
 *
 * A move arrives twice for a click (the POST's answer and the `continued`
 * live frame) and once for Caprock's own (the frame): `announceContinued`
 * passes each on once.
 */
import type { ContinueOnResult, LimitHit, PendingMove, Session, SessionSummary, Subscription, SubscriptionsResponse } from './api'
import { backgroundParts, type BackgroundCounts } from './cockpit'
import type { Character } from '@/components/Characters'
import type { Face } from './faces'
import { resetText } from './subscriptions'

/** "5-hour limit", "Weekly limit", or "Usage limit" for a window Claude Code names otherwise. */
export function limitName(window?: string): string {
  if (window === 'five_hour') return '5-hour limit'
  if (window?.startsWith('seven_day')) return 'Weekly limit'
  return 'Usage limit'
}

/** "2h 14m", "14m", "3d 4h": how long until `at`. */
export function untilText(at: number, now = Date.now()): string {
  const min = Math.max(1, Math.round((at - now) / 60_000))
  if (min < 60) return `${min}m`
  const h = Math.floor(min / 60)
  if (h < 24) return `${h}h ${min % 60}m`
  return `${Math.floor(h / 24)}d ${h % 24}h`
}

/** The strip's first words: the limit, and when it reopens if the plan said and it is still ahead. */
export function limitLine(hit: LimitHit, now = Date.now()): { name: string; back?: string; until?: string } {
  const name = limitName(hit.window)
  if (!hit.resets_at || hit.resets_at <= now) return { name }
  return { name, back: resetText(hit.resets_at / 1000, new Date(now)), until: untilText(hit.resets_at, now) }
}

/** One place a session can go on. */
export interface ContinueChoice {
  target: string
  label: string
  /** The character on its chip. */
  who: Character
  face?: Face
  /** Codex: a new session from a summary, not the same conversation. */
  summary: boolean
}

/** What a chip's tooltip says, honestly. */
export function choiceTitle(c: ContinueChoice): string {
  return c.summary ? 'New Codex session, starts from a summary' : 'Same session, full context'
}

/** A session the strip is for: a Claude Code session Caprock started, still open, stopped at its limit. */
export function atLimit(s: Pick<Session, 'limit_hit' | 'owned' | 'status' | 'agent' | 'kind'> | undefined): boolean {
  return !!s?.limit_hit && s.owned && s.status !== 'ended' && s.kind !== 'shell' && (!s.agent || s.agent === 'claude')
}

/** A session whose automatic move is held back by background work: the strip shows it, limit or not. */
export function moveHeld(s: Pick<SessionSummary, 'pending_move' | 'status' | 'kind'> | undefined): boolean {
  return !!s?.pending_move && s.status !== 'ended' && s.kind !== 'shell'
}

/**
 * The held move's warning (owner, 2026-12-02, translated: "a warning and two
 * options: finish now or wait"): "Dspv hit its limit. Moving to Zen would
 * stop: 2 shells, 1 monitor." Once the user chose Wait: "… Moves to Zen once
 * its background work ends: 2 shells, 1 monitor." The counts are the
 * session's own as the app reads them, else the daemon's.
 */
export function heldMoveLine(pm: PendingMove, live: BackgroundCounts): string {
  const c = live.agents + live.shells + live.monitors > 0 ? live : { agents: pm.agents, shells: pm.shells, monitors: pm.monitors }
  const work = backgroundParts(c)
  const what = pm.reason === 'return' ? `${pm.target_label}'s limit reset.` : `${pm.from_label} hit its limit.`
  const where = pm.reason === 'return' ? 'back' : `to ${pm.target_label}`
  if (pm.waiting) return `${what} Moves ${where} once its background work ends: ${work}.`
  return `${what} Moving ${where} would stop: ${work}.`
}

/** The id a session's own subscription goes by in continue-on's terms. */
export function ownTarget(s: Pick<Session, 'subscription'>): string {
  return s.subscription || 'default'
}

/** Each provider's chip: DeepSeek's whale, Kimi in the wizard's hat, and
 *  OpenRouter (Claude by default, ADR-124) in the propeller cap. */
const PROVIDER_CHOICES: Record<'deepseek' | 'kimi' | 'openrouter', ContinueChoice> = {
  deepseek: { target: 'deepseek', label: 'DeepSeek', who: 'deepseek', summary: false },
  kimi: { target: 'kimi', label: 'Kimi', who: 'lead', face: 'wizard', summary: false },
  openrouter: { target: 'openrouter', label: 'OpenRouter', who: 'lead', face: 'propeller', summary: false },
}

/**
 * Where a session can go on now, in the strip's order: other Claude Code
 * sign-ins, DeepSeek, Kimi and OpenRouter (listed only while their keys are
 * set), then Codex when it is installed and signed in. Never the one it is on.
 */
export function continueChoices(current: string, subs: SubscriptionsResponse | undefined): ContinueChoice[] {
  if (!subs) return []
  const out: ContinueChoice[] = []
  const claude = subs.agents.find((g) => g.agent === 'claude')
  const usable = (s: Subscription) => s.id !== current && s.signed_in
  for (const s of claude?.subscriptions ?? []) {
    if (!usable(s) || s.provider) continue
    out.push({ target: s.id, label: `Claude · ${s.label}`, who: 'lead', face: 'cap', summary: false })
  }
  for (const p of ['deepseek', 'kimi', 'openrouter'] as const) {
    const s = claude?.subscriptions.find((x) => x.provider === p || x.id === p)
    if (s && usable(s)) out.push(PROVIDER_CHOICES[p])
  }
  const codex = subs.agents.find((g) => g.agent === 'codex')
  if (codex?.installed) {
    // Own ids are per agent ('default' is Claude's and Codex's both): a
    // Claude Code session is never on a Codex sign-in, so none is skipped.
    const signed = codex.subscriptions.filter((s) => s.signed_in)
    for (const s of signed) {
      out.push({ target: s.default ? 'codex' : s.id, label: signed.length > 1 ? `Codex · ${s.label}` : 'Codex', who: 'codex', summary: true })
    }
  }
  return out
}

/** Every target Settings can order: the available ones and the saved ones, saved order first. */
export function fallbackRows(saved: readonly string[], available: readonly ContinueChoice[]): { target: string; choice?: ContinueChoice }[] {
  const byTarget = new Map(available.map((c) => [c.target, c]))
  const rows = saved.map((t) => ({ target: t, choice: byTarget.get(t) }))
  for (const c of available) if (!saved.includes(c.target)) rows.push({ target: c.target, choice: c })
  return rows
}

/** A target's name in a sentence: "Kimi", "Claude · Work", "Claude" for the own sign-in. */
export function targetName(target: string, subs?: SubscriptionsResponse): string {
  if (target === 'deepseek') return 'DeepSeek'
  if (target === 'kimi') return 'Kimi'
  if (target === 'openrouter') return 'OpenRouter'
  if (target === 'codex') return 'Codex'
  if (target === 'default') return 'Claude'
  for (const g of subs?.agents ?? []) {
    const s = g.subscriptions.find((x) => x.id === target)
    if (s) return `${g.agent === 'codex' ? 'Codex' : 'Claude'} · ${s.label}`
  }
  return 'another sign-in'
}

/** The toast's sentence, without its Undo: "Moved to Kimi · same session · back to Claude at 18:40". */
export function movedText(r: ContinueOnResult, subs?: SubscriptionsResponse, now = Date.now()): string {
  const parts = [`Moved to ${targetName(r.target, subs)}`, r.same_conversation ? 'same session' : 'new session from a summary']
  if (r.return_at && r.return_at > now) parts.push(`back to ${targetName(r.from, subs)} at ${resetText(r.return_at / 1000, new Date(now))}`)
  return parts.join(' · ')
}

// "Wait": the strip hides for this limit of this session, in this window.
const waited = new Set<string>()
const waitKey = (id: string, hit: LimitHit) => `${id}:${hit.at}`
export function waitedOut(id: string, hit: LimitHit): boolean { return waited.has(waitKey(id, hit)) }
export function waitOut(id: string, hit: LimitHit): void { waited.add(waitKey(id, hit)) }

// Moves, passed on once each.
type Listener = (r: ContinueOnResult) => void
const listeners = new Set<Listener>()
const moves = new Map<string, ContinueOnResult>()
/** When each continuation took over, by its own id (arrivedByMove). */
const arrivals = new Map<string, number>()
const waiters = new Map<string, Set<(r: ContinueOnResult) => void>>()

/** A session moved: tell the workspace, once per move. */
export function announceContinued(r: ContinueOnResult): void {
  const prev = moves.get(r.continued_from)
  if (prev && prev.session_id === r.session_id) return
  moves.set(r.continued_from, r)
  arrivals.set(r.session_id, Date.now())
  for (const fn of waiters.get(r.continued_from) ?? []) fn(r)
  waiters.delete(r.continued_from)
  for (const fn of listeners) fn(r)
}

export function onContinued(fn: Listener): () => void {
  listeners.add(fn)
  return () => { listeners.delete(fn) }
}

/**
 * The move that took `id` away, waiting up to `ms` for one: the original's
 * process is ended once the new one has started, so its terminal can report
 * the exit before the move arrives — and must not become a shell meanwhile.
 */
export function movedAway(id: string, ms: number): Promise<ContinueOnResult | null> {
  const done = moves.get(id)
  if (done) return Promise.resolve(done)
  return new Promise((resolve) => {
    const set = waiters.get(id) ?? new Set()
    const fn = (r: ContinueOnResult) => { clearTimeout(t); resolve(r) }
    const t = setTimeout(() => { set.delete(fn); resolve(null) }, ms)
    set.add(fn)
    waiters.set(id, set)
  })
}

/** How long after a move its session still counts as just moved. */
export const JUST_MOVED_MS = 5 * 60_000

/**
 * This session took over another's tab by a move moments ago (issue #1405;
 * owner, 2026-12-13: moved to another subscription, the session "dropped to
 * the terminal"). `/exit` typed right after a move is a clean exit, but the
 * person is still finding out where their session went: its tab must say what
 * ended and offer it back, not turn into a nameless shell.
 */
export function arrivedByMove(id: string, now = Date.now()): boolean {
  const at = arrivals.get(id)
  return at !== undefined && now - at <= JUST_MOVED_MS
}

/** Tests: forget every move and wait. */
export function resetContinued(): void {
  moves.clear()
  arrivals.clear()
  waiters.clear()
  waited.clear()
}
