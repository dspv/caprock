/**
 * The product-led surfaces: who may speak, when, and only one at a time.
 *
 * Caprock is free for one person and sells one thing — Caprock for Teams —
 * and asks for one favour, a GitHub star (no Premium since 2026-11-27,
 * ADR-022 amended). Every one of those asks is honest on its
 * own; together, stacked on one screen, they turn a tool into a page that
 * wants something. So:
 *
 *  - **One at a time.** Every offer registers here while it is eligible, and
 *    only the highest-priority one renders.
 *  - **One a day.** When a strip's turn ends — it was answered or dismissed
 *    on screen and then left the queue — the time is kept as `nudge-ended`
 *    with the prompts, and no other strip wins until the next local calendar
 *    day. A kind in NOT_HELD (one that answers something happening right
 *    now) is never held; a kind in NO_PAUSE_AFTER (the first-run question)
 *    starts no pause when it ends. Every other kind, and any kind added
 *    later, waits and starts the pause. A
 *    strip already on screen keeps its place (the setup strip, folded or not,
 *    or one skipped item of it). No timer: the held strip shows the first
 *    time the queue is computed on the next day — a strip's render, the
 *    window regaining focus or becoming visible, an offer's own refresh.
 *  - **Only on the reader's own facts.** Each offer has a rule below, a pure
 *    function, tested: two or more people committing to the same code, real
 *    use for the star.
 *  - **Dismissal is remembered on the daemon** (lib/prompts.ts), so it holds
 *    across the app and a browser tab.
 *
 * .ai/04-ui.md § Product-led surfaces is the written version of these rules.
 */
import { useEffect, useId, useSyncExternalStore } from 'react'
import { api, isPairedDevice, type Settings } from '@/lib/api'
import { hydratePrompts, markAnswered, onAnswer, promptAt, syncPromptsWith, type PromptKind } from '@/lib/prompts'
import { shellWindow } from '@/lib/appmode'
import { shell } from '@/lib/shell'
import { sellsHere } from '@/native/platform'

export type NudgeId =
  | 'welcome' | 'teams-nudge' | 'ready-server' | 'share-moment' | 'other-apps' | 'first-question' | 'start-here' | 'setup' | 'brain-cloud' | 'mail' | 'offer' | 'star'

/**
 * Who wins when several are eligible. The offer tied to something happening
 * right now outranks the general ones; the star, which asks a favour rather
 * than answering a problem, comes last.
 */
export const NUDGE_PRIORITY: Record<NudgeId, number> = {
  // The first open's welcome (components/FirstRun.tsx): first Caprock, or
  // link this one to another. It is the first question of all, so every
  // strip waits for its answer.
  welcome: 50,
  'teams-nudge': 40,
  // Answers something happening now (memory ran short today), so it ranks
  // above the general offers.
  'ready-server': 35,
  // "Found Orca, Claude Code, Codex: N sessions are already here"
  // (OtherAppsStrip): on the first open, before the first-run question,
  // because it is the work someone just came from, not a question about us.
  'other-apps': 27,
  // "How did you find Caprock?" (lib/offer.ts, `found-via`): asked from the
  // first open, so above the setup strip, which is due then too and keeps
  // its place even folded.
  'first-question': 26,
  // The newcomer's Start here checklist (components/StartHere.tsx): after the
  // first open's card and question, which it waits for, and above the setup
  // strip, whose phone it also asks for. Never on an install in use.
  'start-here': 25.5,
  // Above the general offers: it sets up the product, it does not sell it.
  setup: 25,
  // 2nd Brain Cloud: a paid offer on the reader's own memories,
  // below setting the product up, above a new part offered once.
  'brain-cloud': 24,
  // A new part of the product, offered once: below the offers tied to what is
  // happening now, above the star.
  mail: 22,
  // A question about a feature that may be built (ADR-062): below every
  // offer about something that exists.
  offer: 21,
  // The share card at a moment of pride (#1178): the least urgent offer that
  // answers anything, but above the star, which never expires and would
  // otherwise hold the slot through a record day that lasts one evening.
  'share-moment': 15,
  star: 10,
}

/** The winner among registered instances: highest priority, then first registered. */
export function pickNudge(entries: { key: string; id: NudgeId; order: number }[]): string | null {
  let best: { key: string; id: NudgeId; order: number } | null = null
  for (const e of entries) {
    if (!best || NUDGE_PRIORITY[e.id] > NUDGE_PRIORITY[best.id]
      || (NUDGE_PRIORITY[e.id] === NUDGE_PRIORITY[best.id] && e.order < best.order)) best = e
  }
  return best?.key ?? null
}

/**
 * The kinds the one-a-day pause never holds back: each answers something
 * happening right now, and a day later it would be about yesterday. Every
 * kind not listed waits, including any added later.
 *
 * The ready server strip: memory ran short on this machine in the last days.
 * Not the team offers: two committers in 30 days, or ten repositories, is a
 * standing fact that is as true tomorrow.
 *
 * The newcomer's Start here checklist: it is the first day's guide, and held
 * to tomorrow it would miss the day it is for.
 */
const NOT_HELD: ReadonlySet<NudgeId> = new Set<NudgeId>(['ready-server', 'start-here'])

/**
 * The kinds whose end starts no pause: answering or skipping one lets the
 * next strip in at once. A different notion from NOT_HELD: these are still
 * held while a pause runs; they only start none.
 *
 * The first-run question: the one question of the first open, and the setup
 * strip, which is how a new install sets Caprock up on day one, comes after
 * it the same day. The card of sessions from other apps likewise: it is part
 * of the first open, and the question follows it. Start here's *Hide* is
 * putting a guide away, not refusing an offer.
 */
const NO_PAUSE_AFTER: ReadonlySet<NudgeId> = new Set<NudgeId>(['welcome', 'other-apps', 'first-question', 'start-here'])

/** The first moment of the local calendar day after `t`. */
export function nextLocalDay(t: number): number {
  const d = new Date(t)
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1).getTime()
}

/**
 * Whether the pause holds `id` back at `now`: a strip's turn ended at
 * `endedAt` (the `nudge-ended` prompt), and it is still that local day.
 */
export function nudgeHeld(id: NudgeId, now: number, endedAt: number | undefined): boolean {
  if (!endedAt || NOT_HELD.has(id)) return false
  return now < nextLocalDay(endedAt)
}

/**
 * Marks that are written while a strip is up but do not answer it: the offer
 * survey's draw and days shown, folding and unfolding the setup strip, and
 * the pause itself. Every other mark — a kind added later too — is an answer.
 */
function isAnswer(kind: PromptKind): boolean {
  if (kind === 'nudge-ended' || kind === 'setup-collapsed' || kind === 'setup-expanded') return false
  if (kind === 'offer-last' || kind.startsWith('offer-variant-')) return false
  return !/^offer-.+-seen-\d+$/.test(kind)
}

/** The offers that sell something: never in the iOS app. */
const SELLING: ReadonlySet<NudgeId> = new Set<NudgeId>(['teams-nudge', 'ready-server', 'brain-cloud', 'offer'])

const slots = new Map<string, { key: string; id: NudgeId; order: number }>()
const listeners = new Set<() => void>()
let counter = 0
let winner: string | null = null
let wonAt = 0
/** The strip on screen when an answer was given here, until it leaves the queue. */
let answered: { key: string; at: number } | null = null
let clock: () => number = () => Date.now()

onAnswer((kind, at) => {
  if (!winner || !isAnswer(kind)) return
  const on = slots.get(winner)
  if (on && NO_PAUSE_AFTER.has(on.id)) return
  answered = { key: winner, at }
})

function recompute() {
  // The answered strip has left the queue: its turn is over, and the pause
  // runs from the answer's own time, the one its snooze counts from.
  if (answered && !slots.has(answered.key)) {
    const at = answered.at
    answered = null
    if (at > (promptAt('nudge-ended') ?? 0)) markAnswered('nudge-ended', at)
  }
  const now = clock()
  const ended = promptAt('nudge-ended')
  // A strip that was on screen before the pause began keeps its place; the
  // rest wait it out. One that won only before a pause from another window
  // arrived (the daemon's answers load after first paint) gives way.
  const onScreen = (e: { key: string }) => e.key === winner && (!ended || wonAt <= ended)
  const open = [...slots.values()].filter((e) => onScreen(e) || !nudgeHeld(e.id, now, ended))
  const next = pickNudge(open)
  if (next === winner) return
  winner = next
  wonAt = now
  for (const l of listeners) l()
}

// A window left open overnight: the queue is computed again when it is looked
// at, not on a timer.
let watching = false
function watchReturn() {
  if (watching || typeof window === 'undefined') return
  watching = true
  window.addEventListener('focus', recompute)
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') recompute() })
}

function subscribe(l: () => void) {
  watchReturn()
  listeners.add(l)
  return () => { listeners.delete(l) }
}

/**
 * Ask for the one slot. Returns true when this instance is the one offer on
 * screen. `eligible` is the offer's own rule; while it is false the instance
 * does not compete.
 */
export function useNudgeSlot(id: NudgeId, offered: boolean): boolean {
  // The iOS app offers nothing for sale (ADR-083): those never compete there.
  const eligible = offered && (sellsHere() || !SELLING.has(id))
  const key = useId()
  useEffect(() => {
    if (!eligible) return
    slots.set(key, { key, id, order: counter++ })
    recompute()
    return () => { slots.delete(key); recompute() }
  }, [key, id, eligible])
  // Every render asks again, so a strip held back yesterday shows on the
  // first render of a new day. Cheap: nothing is told unless the winner moves.
  useEffect(() => { if (eligible) recompute() })
  const won = useSyncExternalStore(subscribe, () => winner)
  return eligible && won === key
}

/** For tests: forget every registration, and go back to the wall clock. */
export function resetNudgeSlots() {
  slots.clear()
  winner = null
  wonAt = 0
  answered = null
  counter = 0
  clock = () => Date.now()
}

/** For tests (rule 13): the time the queue is computed at. */
export function setNudgeClock(now: () => number) {
  clock = now
}

/** For tests: compute the queue now, as a focus or a render would. */
export function recomputeNudges() {
  recompute()
}

let syncing = false

/**
 * Load the daemon's prompt answers and write new ones back. Mounted once by
 * the dashboard's Shell and the app's AppShell. A paired device may not write
 * settings (ADR-029), so its answers stay in its own browser.
 */
export function usePromptSync() {
  useEffect(() => {
    if (syncing) return
    syncing = true
    api.settings().then((s) => { hydratePrompts(s.prompts); recompute() }).catch(() => { /* an older daemon: local answers only */ })
    if (!isPairedDevice()) {
      syncPromptsWith((patch) => {
        void api.saveSettings({ prompts: patch } as unknown as Settings).catch(() => { /* kept locally */ })
      })
    }
  }, [])
}

// ---- The rules ------------------------------------------------------------

/**
 * The star strip: after real use, never on a first run. Three different days
 * with sessions and ten sessions in all — someone who has come back, not
 * someone still finding out what the window is.
 */
export const STAR_MIN_DAYS = 3
export const STAR_MIN_SESSIONS = 10
export function starEligible(totals: { days: number; sessions: number } | undefined): boolean {
  return !!totals && totals.days >= STAR_MIN_DAYS && totals.sessions >= STAR_MIN_SESSIONS
}

/**
 * The setup strip (*Take Caprock with you*): only once Caprock is in use,
 * never on a first open (owner, 2026-12-16). Sessions on two days and three
 * in all — and a day since the strip first looked (`setup-first-seen`),
 * because the history counts sessions from before Caprock was installed, so
 * a new install can meet the first part on its first open.
 */
export const SETUP_MIN_DAYS = 2
export const SETUP_MIN_SESSIONS = 3
export const SETUP_WAIT_MS = 24 * 60 * 60 * 1000
export function setupInUse(totals: { days: number; sessions: number } | undefined, firstSeen: number | undefined, now: number): boolean {
  return !!totals && totals.days >= SETUP_MIN_DAYS && totals.sessions >= SETUP_MIN_SESSIONS
    && !!firstSeen && now - firstSeen >= SETUP_WAIT_MS
}

/** The team nudge: two or more people committed to the listed repositories in 30 days. */
export function teamEligible(sig: { authors: number } | undefined): boolean {
  return !!sig && sig.authors >= 2
}

/** Where the team card links; `ref=app` is the only attribution (rule 4). */
export const TEAMS_URL = 'https://caprock.dev/teams/?ref=app'

/**
 * The quiet Teams line at the foot of Cost (components/TeamsTrialLine): after
 * real use — seven days with spend in the last 30 — and never on a computer
 * already in a Teams server. It asks "Working in a team?", so it needs no
 * team signal.
 */
export const TEAMS_LINE_MIN_DAYS = 7
export function teamsLineEligible(daysWithSpend: number, enrolled: boolean): boolean {
  return !enrolled && daysWithSpend >= TEAMS_LINE_MIN_DAYS
}

/** Where the Teams line links: the page's trial, with its own `ref` (rule 4). */
export const TEAMS_TRIAL_URL = 'https://caprock.dev/teams/?ref=app-cost#pricing'
/** Where the line under the Pipeline's pull request list links (components/TeamPRsLine). */
export const TEAMS_PRS_URL = 'https://caprock.dev/teams/?ref=team-prs#pricing'
/** Where the line for a Claude Team seat under Plan limits links (components/TeamSeatLine). */
export const TEAMS_SEAT_URL = 'https://caprock.dev/teams/?ref=team-seat#pricing'
/** The same line for a Codex sign-in on a ChatGPT Business or Enterprise seat, with no Claude seat (components/TeamSeatLine). */
export const TEAMS_CODEX_SEAT_URL = 'https://caprock.dev/teams/?ref=codex-seat#pricing'
/** Where the line at the foot of Settings → Computers links (components/ComputersTeamLine). `ref=app-computers` is its own attribution (H389). */
export const TEAMS_COMPUTERS_URL = 'https://caprock.dev/teams/?ref=app-computers'
/** Where the work report's last line links when it is copied as text (components/WorkReport). */
export const TEAMS_REPORT_URL = 'https://caprock.dev/teams/?ref=work-report'
export const REPO_URL = 'https://github.com/dspv/caprock'

/**
 * Opens a link in the default browser: the desktop app's `open_external`, a
 * new tab in a browser. Same path as a terminal link (lib/termlinks.ts),
 * without pulling the terminal's code into the dashboard.
 */
export function openExternal(url: string): void {
  const viaPage = () => { window.open(url, '_blank', 'noopener') }
  if (shellWindow()) {
    shell.openExternal(url).catch(viaPage)
    return
  }
  viaPage()
}
