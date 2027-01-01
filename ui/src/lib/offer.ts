/**
 * The offer survey: demand tests for features that may be built, and one
 * question for people who work in a team (ADR-062).
 *
 * Caprock cannot see its users, so it talks to them inside the product.
 * Each offer has its own copy and show rule:
 *
 *  - `found-via` asks how the person found Caprock: from the first open,
 *    ahead of the setup strip, until answered (Send, Skip or ×), never at
 *    phone width. One question, no email (issue #1180).
 *  - `first-size` asks how many developers on the person's team run coding
 *    agents, once, only of someone who pressed Send on `found-via`, and on a
 *    later day than that. One question, no email, the shared rules below. For
 *    a team its thanks links to the Teams page. It comes before the team
 *    cards, and an install that answered or dismissed it is asked none of
 *    them (nor it after them): nobody is asked about a team twice.
 *  - `size-write` is not a card of its own: it is the second step under the
 *    thanks of `first-size` after "6 or more" was sent (SIZE_WRITE below, shown
 *    by OfferStrip), once, and only for that answer. It asks for an address the
 *    developer may write to, with the team's size; it keeps only its own `no`
 *    and `sent` marks, and nothing leaves before its own Send.
 *  - `small-write` is its twin for the answer "2 to 5" (SMALL_WRITE below, H449):
 *    the same second step with no size to choose (`2-5` is sent as it was
 *    answered) and a required address. Its own `no` and `sent` marks.
 *  - `team-needs` asks what a team would need from Caprock, once, and only
 *    where two or more people commit to the listed repositories (the team
 *    card's own signal, lib/nudges.ts). Caprock for Teams is a product, so
 *    its card says so and considers nothing (rule 11).
 *  - `team-invite` is the same question for someone who just showed they have
 *    a colleague: they copied or shared "Send Caprock to a colleague"
 *    (`invite-used`), or sent "A colleague" to `found-via`
 *    (`found-via-colleague`). Once, from the next time the app opens after
 *    either, and never to an install that answered or dismissed `team-needs`
 *    (nor `team-needs` after it): they ask the same thing.
 *  - `team-steady` is the same question for an install that uses Caprock
 *    steadily (7 or more days with sessions) and shows neither sign: not the
 *    team signal, not an invite mark. Once, and never to an install that
 *    answered or dismissed `team-needs` or `team-invite` (nor those after it).
 *  - `team-modal` is the same question inside the Teams window
 *    (components/TeamsModal.tsx), which a person opens by choice. It is never
 *    a strip: it is asked in the window, once, and never to an install that
 *    answered or dismissed any other team card (nor they after it).
 *  - `team-spend` is the same question for an install whose priced calls in
 *    the last 7 days total $200 or more (the daemon's own 7-day history, read
 *    on this machine), before the steady rule applies: no team signal, no
 *    invite mark, fewer than 7 days with sessions. Once, and never to an
 *    install that answered or dismissed another team card (nor they after it).
 *  - `local-models` is a survey every install may see, at most twice.
 *  - `ads` and `youtube` are surveys; each install draws one of the two at
 *    random, locally, and is asked it once.
 *
 * Shared rules (all but `found-via`): after two days with sessions; one offer
 * a day at most across all of them; never again once answered. A survey sends nothing until Send,
 * and then only the chosen answers and the email if typed
 * (internal/api/offer.go). "Not interested" and × send nothing. Every mark is
 * kept with the other prompt answers on the daemon (lib/prompts.ts).
 *
 * The `second-brain` pre-order sale is gone: Second Brain is built and free
 * (owner decision, 2026-10-14). Its id stays in lib/prompts.ts so the marks
 * installs already keep stay valid.
 *
 * The copy is the owner's, word for word (2026-10-14). The answer values are
 * the payload's enums and must match internal/api/offer.go and the site's
 * functions/api/offer.ts. .ai/04-ui.md § Product-led surfaces has the rules.
 */
import { useEffect, useState } from 'react'
import { isDue, markAnswered, promptAt, type OfferId, type PromptKind } from './prompts'

export type { OfferId }

export type OfferQuestion = {
  /** The answer's key in the payload: `q1`, `q2`. */
  key: 'q1' | 'q2'
  label: string
  options: readonly { value: string; label: string }[]
}

/** The step under a thanks: one link, and a line before it when one is needed. */
export type ThanksLink = { note?: string; label: string; url: string }

export type Offer = {
  id: OfferId
  title: string
  line: string
  questions: readonly OfferQuestion[]
  /** Unix ms from which it is never shown. */
  until?: number
  /** Times it may be shown, each on a different day. */
  maxShows: 1 | 2
  /** One of a pair drawn per install, or seen by every install. */
  drawn: boolean
  /** Asked only where the team signal holds (teamEligible, lib/nudges.ts). */
  team?: boolean
  /** Asked only after the person showed they have a colleague (`invite-used`, `found-via-colleague`). */
  invite?: boolean
  /** Asked only after 7 or more days with sessions, with neither the team signal nor an invite mark. */
  steady?: boolean
  /** Asked only where the last 7 days' priced calls total OFFER_SPEND_USD or more, before the steady rule applies. */
  spend?: boolean
  /** Asked inside the Teams window, never as a strip (`teamModalQuestion`). */
  modal?: boolean
  /** Offers that ask the same question: once one is answered or dismissed, this one is not asked. */
  sameAs?: readonly OfferId[]
  /** The email field's label, when "hear when it's ready" would be wrong. */
  emailLabel?: string
  /**
   * The first-run question (`found-via`): asked from the first open rather
   * than after two days, ahead of the setup strip (`first-question` in
   * lib/nudges.ts), never at phone width, and until answered.
   */
  first?: boolean
  /**
   * A one-press card: one question, which is the title, no email field, and
   * its own disclosure, dismiss and thanks.
   */
  oneTap?: {
    disclosure: string
    dismiss: string
    thanks: string
    /** A link under the thanks, for these answers only; the thanks then stays until closed. */
    link?: { answers: readonly string[]; label: string; url: string }
  }
  /** The step under the thanks, by the team size sent (`q2`); the thanks then stays until closed. */
  sizeLinks?: Readonly<Record<string, ThanksLink>>
  /** Asked only once this offer's answer was sent, on a later day than that. */
  after?: OfferId
}

const WORK_QUESTIONS: readonly OfferQuestion[] = [
  {
    key: 'q1',
    label: 'How many hours a day do you work?',
    options: [
      { value: 'under-4', label: 'Under 4' },
      { value: '4-8', label: '4–8' },
      { value: '8-12', label: '8–12' },
      { value: '12+', label: '12+' },
    ],
  },
  {
    key: 'q2',
    label: 'How much of that is in Caprock?',
    options: [
      { value: 'under-30', label: 'Under 30%' },
      { value: '30-70', label: '30–70%' },
      { value: 'over-70', label: 'Over 70%' },
    ],
  },
]

/** The question for teams, shared by `team-needs`, `team-invite`, `team-steady`, `team-spend` and `team-modal`. */
const TEAM_QUESTIONS: readonly OfferQuestion[] = [
  {
    key: 'q1',
    label: 'What matters most?',
    options: [
      { value: 'cost-shipped', label: 'What agents cost and shipped' },
      { value: 'budgets-rules', label: 'Budgets and rules before the bill' },
      { value: 'shared-memory', label: 'Sharing what agents learned' },
      { value: 'other', label: 'Something else' },
    ],
  },
  {
    key: 'q2',
    label: 'How many developers run agents?',
    options: [
      { value: '2-5', label: '2–5' },
      { value: '6-20', label: '6–20' },
      { value: '21-50', label: '21–50' },
      { value: 'over-50', label: 'Over 50' },
    ],
  },
]

/** A larger team is shown the Teams page; up to five, the free server. */
const TEAM_PAGE: ThanksLink = { label: 'See Caprock for Teams', url: 'https://caprock.dev/teams/?ref=team-answered' }

/** The step after the question for teams, asked as a strip. The address holds no answer. */
const TEAM_SIZE_LINKS: Readonly<Record<string, ThanksLink>> = {
  '2-5': {
    note: 'Caprock Teams is free for up to 5 developers.',
    label: 'Install your own server',
    url: 'https://caprock.dev/teams/install/?ref=team-answered',
  },
  '6-20': TEAM_PAGE,
  '21-50': TEAM_PAGE,
  'over-50': TEAM_PAGE,
}

/** The words of a one-press card. */
const ONE_TAP = {
  disclosure: 'Sends this one answer to caprock.dev. Nothing else.',
  dismiss: 'Skip',
  thanks: 'Thanks. That helps us decide.',
}

/** The second step under the thanks of `first-size` "6 or more" (W466, H220). Never one of OFFERS: it is shown by the strip, not drawn by a rule. */
export const SIZE_WRITE = {
  id: 'size-write' as const,
  title: 'Want the developer to write to you about your team?',
  question: {
    key: 'q2' as const,
    label: 'Developers who run agents',
    options: [
      { value: '6-20', label: '6–20' },
      { value: '21-50', label: '21–50' },
      { value: 'over-50', label: 'Over 50' },
    ],
  } satisfies OfferQuestion,
  emailLabel: 'Email',
  send: 'Send',
  dismiss: 'No thanks',
  disclosure: 'Sends the team size and your email to caprock.dev, so the developer can write back. Nothing else.',
  thanks: 'Thanks. The developer will write to you.',
}

/** Whether the second step may still be shown: not answered, not closed. */
export function sizeWriteDue(now: number): boolean {
  return isDue(kind(SIZE_WRITE.id, 'no'), now) && isDue(kind(SIZE_WRITE.id, 'sent'), now)
}

/** The same step under the thanks of `first-size` "2 to 5" (W605, H449): no size to choose, the answer is sent as it was given. */
export const SMALL_WRITE = {
  id: 'small-write' as const,
  title: SIZE_WRITE.title,
  size: '2-5',
  emailLabel: SIZE_WRITE.emailLabel,
  send: SIZE_WRITE.send,
  dismiss: SIZE_WRITE.dismiss,
  disclosure: SIZE_WRITE.disclosure,
  thanks: SIZE_WRITE.thanks,
}

/** Whether the small team's second step may still be shown: not answered, not closed. */
export function smallWriteDue(now: number): boolean {
  return isDue(kind(SMALL_WRITE.id, 'no'), now) && isDue(kind(SMALL_WRITE.id, 'sent'), now)
}

/** In the order they are tried: the first eligible one is the day's offer. */
export const OFFERS: readonly Offer[] = [
  {
    id: 'found-via',
    title: 'How did you find Caprock?',
    line: 'One question, asked once.',
    questions: [
      {
        key: 'q1',
        label: 'How did you find Caprock?',
        options: [
          { value: 'colleague', label: 'A colleague' },
          { value: 'video', label: 'A video' },
          { value: 'ai', label: 'ChatGPT or another AI' },
          { value: 'search', label: 'Search' },
          { value: 'post', label: 'A post' },
          { value: 'other', label: 'Other' },
        ],
      },
    ],
    maxShows: 1,
    drawn: false,
    first: true,
    oneTap: ONE_TAP,
  },
  {
    id: 'first-size',
    title: 'How many developers on your team run coding agents?',
    line: 'One question, asked once.',
    questions: [
      {
        key: 'q1',
        label: 'How many developers on your team run coding agents?',
        options: [
          { value: 'alone', label: 'Just me' },
          { value: '2-5', label: '2 to 5' },
          { value: '6-plus', label: '6 or more' },
        ],
      },
    ],
    maxShows: 1,
    drawn: false,
    after: 'found-via',
    sameAs: ['team-needs', 'team-invite', 'team-steady', 'team-spend', 'team-modal'],
    oneTap: {
      ...ONE_TAP,
      link: { answers: ['2-5', '6-plus'], label: 'See Caprock for Teams', url: 'https://caprock.dev/teams/?ref=first-size' },
    },
  },
  {
    id: 'team-needs',
    title: 'What would your team need from Caprock?',
    line: 'Other people commit to your repositories. Caprock for Teams shows every laptop\'s agents and cost on a server your team runs.',
    questions: TEAM_QUESTIONS,
    sizeLinks: TEAM_SIZE_LINKS,
    maxShows: 1,
    drawn: false,
    team: true,
    sameAs: ['first-size', 'team-invite', 'team-steady', 'team-spend', 'team-modal'],
    emailLabel: 'Email, if you want the developer to write back (optional)',
  },
  {
    id: 'team-invite',
    title: 'What would your team need from Caprock?',
    line: 'You know someone else who runs coding agents. Caprock for Teams shows every laptop\'s agents and cost on a server your team runs.',
    questions: TEAM_QUESTIONS,
    sizeLinks: TEAM_SIZE_LINKS,
    maxShows: 1,
    drawn: false,
    invite: true,
    sameAs: ['first-size', 'team-needs', 'team-steady', 'team-spend', 'team-modal'],
    emailLabel: 'Email, if you want the developer to write back (optional)',
  },
  {
    id: 'team-steady',
    title: 'What would your team need from Caprock?',
    line: 'You run coding agents most weeks. Caprock for Teams shows every laptop\'s agents and cost on a server your team runs.',
    questions: TEAM_QUESTIONS,
    sizeLinks: TEAM_SIZE_LINKS,
    maxShows: 1,
    drawn: false,
    steady: true,
    sameAs: ['first-size', 'team-needs', 'team-invite', 'team-spend', 'team-modal'],
    emailLabel: 'Email, if you want the developer to write back (optional)',
  },
  {
    id: 'team-spend',
    title: 'What would your team need from Caprock?',
    line: 'Caprock for Teams shows every laptop\'s agents and cost on a server your team runs.',
    questions: TEAM_QUESTIONS,
    sizeLinks: TEAM_SIZE_LINKS,
    maxShows: 1,
    drawn: false,
    spend: true,
    sameAs: ['first-size', 'team-needs', 'team-invite', 'team-steady', 'team-modal'],
    emailLabel: 'Email, if you want the developer to write back (optional)',
  },
  {
    id: 'team-modal',
    title: 'What would your team need from Caprock?',
    line: 'You opened Caprock for Teams. It shows every laptop\'s agents and cost on a server your team runs.',
    questions: TEAM_QUESTIONS,
    maxShows: 1,
    drawn: false,
    modal: true,
    sameAs: ['first-size', 'team-needs', 'team-invite', 'team-steady', 'team-spend'],
    emailLabel: 'Email, if you want the developer to write back (optional)',
  },
  {
    id: 'local-models',
    title: 'Would you run Hugging Face models on this computer from Caprock?',
    line: 'We\'re considering it: pick a model, Caprock checks it fits your machine, downloads it and runs it.',
    questions: [
      {
        key: 'q1',
        label: 'What would you run first?',
        options: [
          { value: 'coding', label: 'Coding model for agents' },
          { value: 'chat', label: 'Chat and writing' },
          { value: 'search', label: 'Search over my files' },
          { value: 'trying', label: 'Just trying models' },
        ],
      },
      {
        key: 'q2',
        label: 'What is this computer?',
        options: [
          { value: 'mac-16', label: 'Mac, 16 GB or less' },
          { value: 'mac-24-64', label: 'Mac, 24–64 GB' },
          { value: 'mac-96', label: 'Mac, 96 GB+' },
          { value: 'pc-nvidia', label: 'PC with an NVIDIA GPU' },
          { value: 'other', label: 'Other' },
        ],
      },
    ],
    maxShows: 2,
    drawn: false,
  },
  {
    id: 'ads',
    title: 'Would you watch short ads in Caprock to earn money?',
    line: 'We\'re considering an opt-in: a short ad while agents work, and you get paid for it.',
    questions: WORK_QUESTIONS,
    maxShows: 1,
    drawn: true,
  },
  {
    id: 'youtube',
    title: 'Would you watch YouTube in Caprock while agents work?',
    line: 'We\'re considering a small player on the left, so you don\'t switch windows while you wait.',
    questions: WORK_QUESTIONS,
    maxShows: 1,
    drawn: true,
  },
]

export function offerById(id: OfferId): Offer {
  return OFFERS.find((o) => o.id === id)!
}

/** Days with sessions before any offer is shown: someone who came back. */
export const OFFER_MIN_DAYS = 2

/** Days with sessions from which `team-steady` is asked: someone who works with agents every week. */
export const OFFER_STEADY_DAYS = 7

/** Priced calls in the last 7 days, in dollars, from which `team-spend` is asked. */
export const OFFER_SPEND_USD = 200

/** How long the keyboard must be still before a card appears. */
export const OFFER_QUIET_MS = 20_000

const kind = (id: OfferId, mark: 'no' | 'sent' | 'seen-1' | 'seen-2') => `offer-${id}-${mark}` as PromptKind

/** The local calendar day of a time, for "different days". */
export function dayOf(ms: number): string {
  const d = new Date(ms)
  return `${d.getFullYear()}-${d.getMonth() + 1}-${d.getDate()}`
}

/** Which of the pair this install drew, without drawing. */
export function drawnVariant(): 'ads' | 'youtube' | null {
  const ads = promptAt('offer-variant-ads')
  const yt = promptAt('offer-variant-youtube')
  if (ads && yt) return yt < ads ? 'youtube' : 'ads' // two windows drew at once: the earlier draw wins
  if (ads) return 'ads'
  if (yt) return 'youtube'
  return null
}

let pending: 'ads' | 'youtube' | null = null

/**
 * This install's draw: the one kept, or one made now for this page and kept
 * only when its card is actually shown (markShown) — an install that never
 * qualifies never records a draw. `rand` is injectable for tests.
 */
export function currentDraw(rand: () => number = Math.random): 'ads' | 'youtube' {
  const had = drawnVariant()
  if (had) return had
  pending ??= rand() < 0.5 ? 'ads' : 'youtube'
  return pending
}

/** For tests: forget a draw not yet kept. */
export function resetPendingDraw() {
  pending = null
}

/** When this page was opened: an invite moment before it counts as "the next time the app opens". */
const PAGE_OPENED = Date.now()

/** Whether the person showed they have a colleague (`invite-used`, `found-via-colleague`) before `opened`. */
function inviteMoment(opened: number): boolean {
  return [promptAt('invite-used'), promptAt('found-via-colleague')].some((t) => !!t && t < opened)
}

/**
 * Whether `offer` may be shown today, by its own marks and the shared ones.
 * `team` is the team signal: a question for teams is never asked without it.
 */
export function offerShowable(offer: Offer, now: number, rand: () => number = Math.random, team = false, opened: number = PAGE_OPENED, days = 0, weekUsd = 0): boolean {
  if (offer.team && !team) return false
  if (offer.steady && (team || days < OFFER_STEADY_DAYS || !!promptAt('invite-used') || !!promptAt('found-via-colleague'))) return false
  if (offer.spend && (team || days >= OFFER_STEADY_DAYS || weekUsd < OFFER_SPEND_USD || !!promptAt('invite-used') || !!promptAt('found-via-colleague'))) return false
  if (offer.invite && !inviteMoment(opened)) return false
  if (offer.after) {
    const sentAt = promptAt(kind(offer.after, 'sent'))
    if (!sentAt || sentAt > now || dayOf(sentAt) === dayOf(now)) return false
  }
  if (offer.sameAs?.some((s) => !isDue(kind(s, 'no'), now) || !isDue(kind(s, 'sent'), now))) return false
  if (!isDue(kind(offer.id, 'no'), now) || !isDue(kind(offer.id, 'sent'), now)) return false
  if (offer.until !== undefined && now >= offer.until) return false
  if (offer.drawn && currentDraw(rand) !== offer.id) return false
  const today = dayOf(now)
  const seen = [promptAt(kind(offer.id, 'seen-1')), promptAt(kind(offer.id, 'seen-2'))].filter((v): v is number => !!v)
  const shownToday = seen.some((t) => dayOf(t) === today)
  // One offer a day across all of them: another one already had today.
  const last = promptAt('offer-last')
  if (last && dayOf(last) === today && !shownToday) return false
  return shownToday || seen.length < offer.maxShows
}

/**
 * The offer for today, or null: real use first, then the first offer in
 * OFFERS whose rules allow it. Records nothing.
 */
export function offerForToday(totals: { days: number } | undefined, now: number, rand: () => number = Math.random, team = false, opened: number = PAGE_OPENED, weekUsd = 0): Offer | null {
  if (!totals || totals.days < OFFER_MIN_DAYS) return null
  return OFFERS.find((o) => !o.first && !o.modal && offerShowable(o, now, rand, team, opened, totals.days, weekUsd)) ?? null
}

/**
 * The team question for the Teams window, or null when this install answered
 * or dismissed it or any other team card. Records nothing and takes no part
 * in the one-offer-a-day rule: the window is opened by choice. Closing the
 * window is not a dismissal. The window's own gates (a paired phone, the
 * daemon's answers read) are the caller's.
 */
export function teamModalQuestion(now: number): Offer | null {
  const o = OFFERS.find((x) => x.modal)
  if (!o) return null
  const ids: OfferId[] = [o.id, ...(o.sameAs ?? [])]
  return ids.every((id) => isDue(kind(id, 'no'), now) && isDue(kind(id, 'sent'), now)) ? o : null
}

/**
 * The first-run question, or null once it was answered — Send, Skip or ×.
 * No wait for days of use, the keyboard or one offer a day: it is the first
 * thing the window asks, and it asks it until it has an answer. Records
 * nothing; the strip's other gates (a phone, a permission prompt, the
 * daemon's answers read) are the caller's.
 */
export function firstQuestion(now: number): Offer | null {
  const o = OFFERS.find((x) => x.first)
  if (!o || !isDue(kind(o.id, 'no'), now) || !isDue(kind(o.id, 'sent'), now)) return null
  return o
}

/**
 * Record that `offer` is on screen today: its show for the day (once a
 * day), the shared day mark, and for a drawn offer the draw itself.
 */
export function markShown(offer: Offer, now: number) {
  if (offer.drawn && !drawnVariant()) markAnswered(offer.id === 'ads' ? 'offer-variant-ads' : 'offer-variant-youtube', now)
  const today = dayOf(now)
  const s1 = promptAt(kind(offer.id, 'seen-1'))
  const s2 = promptAt(kind(offer.id, 'seen-2'))
  if ((s1 && dayOf(s1) === today) || (s2 && dayOf(s2) === today)) return
  markAnswered(s1 ? kind(offer.id, 'seen-2') : kind(offer.id, 'seen-1'), now)
  markAnswered('offer-last', now)
}

/** A final answer: never shown again. */
export function markOfferAnswered(offer: Offer, how: 'no' | 'sent', now: number) {
  markAnswered(kind(offer.id, how), now)
}

/**
 * The QA switch: `?offer=<id>` in the page's address shows that offer now,
 * whatever the gates say. It records nothing, so it can be used again; Send
 * still goes through the daemon, so point CAPROCK_OFFER_URL at a stub first.
 */
export function forcedOffer(search: string = typeof location === 'undefined' ? '' : location.search): Offer | null {
  const v = new URLSearchParams(search).get('offer')
  return OFFERS.find((o) => o.id === v && !o.modal) ?? null
}

let lastKey = 0
let listening = false

/**
 * True once the keyboard has been still for `ms` since mount, and true from
 * then on. A card that appears mid-keystroke moves the line someone is
 * typing on; one that appears in a pause does not. Latched, so it does not
 * vanish when typing resumes.
 */
export function useKeyboardQuiet(ms: number): boolean {
  const [quiet, setQuiet] = useState(ms <= 0)
  useEffect(() => {
    if (quiet) return
    if (!listening) {
      listening = true
      window.addEventListener('keydown', () => { lastKey = Date.now() }, true)
    }
    const start = Date.now()
    let t = 0
    const check = () => {
      const wait = Math.max(start, lastKey) + ms - Date.now()
      if (wait <= 0) setQuiet(true)
      else t = window.setTimeout(check, wait)
    }
    check()
    return () => window.clearTimeout(t)
  }, [ms, quiet])
  return quiet
}
