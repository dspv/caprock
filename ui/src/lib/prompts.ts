/**
 * When to offer something, and when to shut up about it.
 *
 * The share card only ever appeared at a money milestone — $1,000, $5,000,
 * $10,000. Someone whose spend never reaches a round number was never asked at
 * all, and the offer is worth making to them too: a week of work is a thing
 * people post about, and it does not require having spent four figures.
 *
 * The rule that matters is the second one. An offer that reappears on every
 * page load is a banner people learn not to see, and the fix is not "show it
 * less" but "remember that this person already answered". Dismissing one puts
 * it away for a full period; taking it puts it away too, because someone who
 * just shared this week's numbers has nothing new to share tomorrow.
 *
 * Where the answers live: in the daemon's settings (`prompts`, an id → Unix
 * ms map), mirrored in this browser's storage. The daemon copy is the one
 * that counts — "I starred it" said in the desktop app must hold in a browser
 * tab too, and browser storage is per origin and per window. The local copy
 * is what a test, a paired phone (which may not write settings) or an older
 * daemon falls back to. Nothing leaves the machine either way (rule 4).
 */
import { useSyncExternalStore } from 'react'

export type PromptKind =
  | 'nudge-ended'
  | 'share-week' | 'share-month'
  | 'share-record' | 'share-month-end' | 'share-merged-100' | 'share-merged-500' | 'share-merged-1000' | 'share-year-2026'
  | 'teams-banner' | 'teams-nudge' | 'teams-line-hidden' | 'teams-prs-hidden' | 'teams-seat-hidden' | 'teams-computers-hidden'
  | 'star-dismissed' | 'star-done'
  | 'setup-later' | 'setup-phone-skip' | 'setup-telegram-skip' | 'setup-collapsed' | 'setup-expanded'
  | 'setup-phone-done' | 'setup-first-seen'
  | 'mail-later' | 'mail-done'
  | 'invite-used' | 'found-via-colleague'
  | 'ready-server-later' | 'ready-server-soon'
  | 'brain-cloud-later' | 'brain-cloud-no'
  | 'other-apps-done'
  | 'welcome-done'
  | 'start-here-new' | 'start-here-hidden'
  | 'start-here-agent' | 'start-here-message' | 'start-here-two' | 'start-here-phone'
  | OfferPromptKind

/**
 * The offer survey's answers (lib/offer.ts, ADR-062): which of the two
 * draw-one questions this install drew, the day any offer last showed, and
 * per offer a final answer (`no`, `sent`) and the days it was shown.
 */
export const OFFER_IDS = ['ads', 'youtube', 'second-brain', 'local-models', 'team-needs', 'team-invite', 'team-steady', 'team-spend', 'team-modal', 'found-via', 'first-size', 'size-write', 'small-write'] as const
export type OfferId = (typeof OFFER_IDS)[number]
const OFFER_MARKS = ['no', 'sent', 'seen-1', 'seen-2'] as const
type OfferPromptKind = 'offer-variant-ads' | 'offer-variant-youtube' | 'offer-last'
  | `offer-${OfferId}-${(typeof OFFER_MARKS)[number]}`
const OFFER_PERIODS = Object.fromEntries([
  'offer-variant-ads', 'offer-variant-youtube', 'offer-last',
  ...OFFER_IDS.flatMap((id) => OFFER_MARKS.map((m) => `offer-${id}-${m}`)),
].map((k) => [k, Number.POSITIVE_INFINITY])) as Record<OfferPromptKind, number>

const KEY = 'caprock-prompts'
const DAY = 24 * 60 * 60 * 1000

const PERIOD_MS: Record<PromptKind, number> = {
  // When the last bottom strip's turn ended (lib/nudges.ts): the others wait
  // for the next calendar day. Read by the day, not by this period.
  'nudge-ended': DAY,
  'share-week': 7 * DAY,
  'share-month': 30 * DAY,
  // The share card's moments (lib/shareprompt.ts): one mark per moment, read
  // by its own rule there (a record day per day, a month's end per month, a
  // round count for good), never through isDue.
  'share-record': Number.POSITIVE_INFINITY,
  'share-month-end': Number.POSITIVE_INFINITY,
  'share-merged-100': Number.POSITIVE_INFINITY,
  'share-merged-500': Number.POSITIVE_INFINITY,
  'share-merged-1000': Number.POSITIVE_INFINITY,
  // The year card, offered once from 2026-12-15 (lib/yearcard.ts).
  'share-year-2026': Number.POSITIVE_INFINITY,
  // The team card shows only to someone whose repositories have other
  // committers, the one reader it fits, so it comes back after two weeks
  // (owner, 2026-11-26).
  'teams-banner': 14 * DAY,
  'teams-nudge': 14 * DAY,
  // The quiet Teams line at the foot of Cost (TeamsTrialLine): *Hide* is
  // 90 days of silence.
  'teams-line-hidden': 90 * DAY,
  // The line under the Pipeline's pull request list (TeamPRsLine): the same.
  'teams-prs-hidden': 90 * DAY,
  // The line for a Team seat under Plan limits (TeamSeatLine): the same.
  'teams-seat-hidden': 90 * DAY,
  // The line at the foot of the Computers list (ComputersTeamLine): the same.
  'teams-computers-hidden': 90 * DAY,
  'star-dismissed': 30 * DAY,
  // "I starred it" is final.
  'star-done': Number.POSITIVE_INFINITY,
  // The setup strip: *Later* puts it away for three days (a week, on ×, until
  // 2026-10-15); "Not needed" on one item is final for that item. Once a
  // phone is connected, or the phone is "Not needed", it is gone: Telegram
  // alone never keeps it up. × folds it to a chip in the status
  // bar and the chip unfolds it: two marks kept for good, the later one wins
  // (a max-merge store cannot clear a mark, so unfolding is a mark too).
  'setup-later': 3 * DAY,
  'setup-phone-skip': Number.POSITIVE_INFINITY,
  'setup-telegram-skip': Number.POSITIVE_INFINITY,
  'setup-collapsed': Number.POSITIVE_INFINITY,
  'setup-expanded': Number.POSITIVE_INFINITY,
  // Facts the setup strip notes, not answers: a phone was seen paired with
  // this computer (so revoking it, or a device list that fails to load after
  // a restart, never brings the strip back), and the first time the strip
  // looked at all (it waits a day from then, never on a first open).
  'setup-phone-done': Number.POSITIVE_INFINITY,
  'setup-first-seen': Number.POSITIVE_INFINITY,
  // The Mail offer: × is "not now" for a month; opening Mail answers it for good.
  'mail-later': 30 * DAY,
  'mail-done': Number.POSITIVE_INFINITY,
  // The ready server banner (ADR-114): *Not now* is two weeks of silence.
  // The daemon reads the same mark, so it does not even ask caprock.dev
  // whether servers are on sale meanwhile.
  'ready-server-later': 14 * DAY,
  // *Remind me later* beside it: three days. The daemon reads this one too.
  'ready-server-soon': 3 * DAY,
  // 2nd Brain Cloud, as the ready server's: Remind me later is two weeks, Not now two months.
  'brain-cloud-later': 14 * DAY,
  'brain-cloud-no': 60 * DAY,
  // The first-run card of sessions from other apps (OtherAppsStrip): shown
  // once; dismissing it or continuing a session from it is final. Settings →
  // Sessions from other apps shows the same list whenever wanted.
  'other-apps-done': Number.POSITIVE_INFINITY,
  // The first open's welcome (components/FirstRun.tsx): first Caprock, or
  // link this one to another. Answered once, for good.
  'welcome-done': Number.POSITIVE_INFINITY,
  // Start here (lib/starthere.ts): that this computer was a newcomer's on its
  // first open, each checklist step seen done, and *Hide*. Facts, kept for
  // good; none of them makes an install look used (isFreshInstall).
  'start-here-new': Number.POSITIVE_INFINITY,
  'start-here-hidden': Number.POSITIVE_INFINITY,
  'start-here-agent': Number.POSITIVE_INFINITY,
  'start-here-message': Number.POSITIVE_INFINITY,
  'start-here-two': Number.POSITIVE_INFINITY,
  'start-here-phone': Number.POSITIVE_INFINITY,
  // Why the team question may be asked of someone with a colleague (lib/offer.ts
  // `team-invite`): the day they copied or shared the invite, and the day they
  // sent "A colleague" as how they found Caprock. Facts, kept for good.
  'invite-used': Number.POSITIVE_INFINITY,
  'found-via-colleague': Number.POSITIVE_INFINITY,
  // The offer survey (lib/offer.ts, ADR-062): every mark is a fact kept for
  // good — a draw, a final answer, a day it was shown.
  ...OFFER_PERIODS,
}

type Store = Partial<Record<PromptKind, number>>

const listeners = new Set<() => void>()
let persist: ((patch: Store) => void) | null = null
let hydrated = false

/**
 * Whether the daemon's answers have been read in this page. A question asked
 * from the first open (lib/offer.ts, `first`) waits for it, so one already
 * answered in the app is not asked again in a browser tab whose own storage
 * is still empty.
 */
export function usePromptsHydrated(): boolean {
  return useSyncExternalStore(subscribe, () => hydrated)
}

let freshInstall = false

/** The prefix of Start here's marks, which say nothing about an install being in use. */
const START_HERE_PREFIX = 'start-here-'

/**
 * Whether the daemon had no answers at all when this page first read them:
 * a new install's first open. False until read, and false for good after
 * any card or question was ever answered or shown on this computer.
 */
export function isFreshInstall(): boolean {
  return freshInstall
}

/** For tests: back to "the daemon's answers not read yet". */
export function resetPromptsHydrated() {
  hydrated = false
  freshInstall = false
}

function readLocal(): Store {
  try {
    const raw = localStorage.getItem(KEY)
    const v = raw ? (JSON.parse(raw) as unknown) : {}
    return v && typeof v === 'object' ? (v as Store) : {}
  } catch {
    // A corrupt or unavailable store must not take the dashboard down; the
    // worst case is being asked once more than intended.
    return {}
  }
}

// Read through on every call rather than cached: the store is a few bytes, and
// a cache is one more copy that can disagree with what a test or another tab
// just wrote.
function read(): Store {
  return readLocal()
}

function write(s: Store) {
  try {
    localStorage.setItem(KEY, JSON.stringify(s))
  } catch { /* private mode, quota — the offer just repeats */ }
  for (const l of listeners) l()
}

/**
 * Merge the daemon's answers in. The later answer wins per prompt, so a
 * dismissal made in one window is never undone by an older one from another.
 */
export function hydratePrompts(remote: Record<string, number> | undefined) {
  if (!hydrated) {
    // A daemon that has never kept an answer to any card or question is a new
    // install: the one time the import card may greet someone (owner,
    // 2026-12-06, translated: "only at the first launch of a new install;
    // when someone uses Caprock they need nothing more").
    // Start here's own marks (lib/starthere.ts) do not count: noting that a
    // first open was a newcomer's must not stop the welcome from asking again
    // on a reload before it was answered, as it did before they existed.
    freshInstall = !remote || Object.keys(remote).every((k) => k.startsWith(START_HERE_PREFIX))
    hydrated = true
    for (const l of listeners) l()
  }
  if (!remote) return
  const cur = { ...read() }
  let changed = false
  for (const [k, v] of Object.entries(remote)) {
    if (!(k in PERIOD_MS) || typeof v !== 'number') continue
    const kind = k as PromptKind
    if ((cur[kind] ?? 0) < v) { cur[kind] = v; changed = true }
  }
  if (changed) write(cur)
}

/**
 * Turn on writing answers to the daemon. Called once by the dashboard and the
 * app at start; tests never call it, so they stay on browser storage alone.
 */
export function syncPromptsWith(save: (patch: Store) => void) {
  persist = save
}

/** When this prompt was last answered, in Unix ms; undefined if never. */
export function promptAt(kind: PromptKind): number | undefined {
  return read()[kind]
}

/** Re-renders on any answer; returns the raw store so it can be compared. */
export function usePromptStore(): string {
  return useSyncExternalStore(subscribe, () => { try { return localStorage.getItem(KEY) ?? '' } catch { return '' } })
}

/** Whether this prompt is due: never answered, or answered a period ago. */
export function isDue(kind: PromptKind, now: number): boolean {
  const last = read()[kind]
  if (!last) return true
  return now - last >= PERIOD_MS[kind]
}

/**
 * Record that the person answered — by taking it or by dismissing it.
 *
 * Answering the monthly offer also answers the weekly one. They show the same
 * kind of thing, so someone who just dismissed "here is your month" does not
 * want "here is your week" tomorrow; without this the two take turns nagging.
 * The reverse does not hold: dismissing a week says nothing about the month.
 */
export function markAnswered(kind: PromptKind, now: number) {
  keep(kind, now, true)
}

/**
 * Record a mark that is not the person answering a strip: something they did
 * elsewhere that the strips' rules read, such as opening Mail (`mail-done`,
 * which puts the Mail strip away for good). Stored and synced exactly as an
 * answer, but the strip on screen is not told, so it starts no "one strip a
 * day" pause (lib/nudges.ts): opening a screen is not answering a nudge.
 */
export function notePrompt(kind: PromptKind, now: number) {
  keep(kind, now, false)
}

function keep(kind: PromptKind, now: number, answer: boolean) {
  const patch: Store = { [kind]: now }
  if (kind === 'share-month') patch['share-week'] = now
  if (answer) for (const l of answerListeners) l(kind, now)
  write({ ...read(), ...patch })
  try { persist?.(patch) } catch { /* the local copy still holds */ }
}

const answerListeners = new Set<(kind: PromptKind, at: number) => void>()

/**
 * Hear every answer given in this window, before it is stored — lib/nudges.ts
 * uses it to tell which strip on screen was just answered. Not called for
 * answers arriving from the daemon (hydratePrompts), nor for marks noted
 * with notePrompt.
 */
export function onAnswer(l: (kind: PromptKind, at: number) => void): () => void {
  answerListeners.add(l)
  return () => { answerListeners.delete(l) }
}

/**
 * Which offer to make, when more than one is due.
 *
 * Monthly wins: it is the rarer event and the bigger number, and showing both
 * at once is how a dashboard turns into a pile of banners. Answering it also
 * answers the weekly one (see markAnswered), so the two cannot take turns
 * nagging on consecutive days.
 */
export function dueShare(now: number): 'share-week' | 'share-month' | null {
  if (isDue('share-month', now)) return 'share-month'
  if (isDue('share-week', now)) return 'share-week'
  return null
}

/** Clear everything. Exported for tests and for a settings-screen reset. */
export function resetPrompts() {
  try { localStorage.removeItem(KEY) } catch { /* nothing to clear */ }
  for (const l of listeners) l()
}

function subscribe(l: () => void) {
  listeners.add(l)
  return () => { listeners.delete(l) }
}

/**
 * Re-renders when any answer changes — a dismissal arriving from the daemon
 * after first paint, or one given in another component — and reports whether
 * `kind` is due.
 */
export function usePromptDue(kind: PromptKind, now: number): boolean {
  const last = useSyncExternalStore(subscribe, () => read()[kind] ?? 0)
  return !last || now - last >= PERIOD_MS[kind]
}
