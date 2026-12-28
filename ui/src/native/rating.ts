/**
 * When the iPhone app asks for a rating (owner, 2026-12-28).
 *
 * The sheet is Apple's (RatingPlugin in ios-app's SceneDelegate.swift): iOS
 * shows it at most three times a year, not at all when the person turned such
 * questions off, and never says what they did. This decides the moment: right
 * after an answer reached a session, for someone who has been answering from
 * this phone for a while. Never at a launch, after an error or in the demo.
 *
 * What it counts stays in this app's storage and is sent nowhere.
 */
import { registerPlugin } from '@capacitor/core'
import { ANSWERED_EVENT } from '@/lib/api'

const KEY = 'caprock.rating'
const DAY = 86_400_000
/** From the first answer to the first question. */
export const FIRST_AFTER_DAYS = 3
/** Answers, and the different days they were given on, before asking. */
export const MIN_ANSWERS = 10
export const MIN_DAYS = 3
/** Between one question and the next. */
export const AGAIN_AFTER_DAYS = 120
/** After the answer lands, so the sheet does not cover the moment itself. */
export const PAUSE_MS = 2500

/** The App Store's own page for writing a review: Settings → Rate Caprock. */
export const RATE_URL = 'https://apps.apple.com/app/id6827747312?action=write-review'

export interface RatingState {
  first: number
  answers: number
  days: number
  lastDay: number
  asked: number
}

/** The count with one more answer at `now`. */
export function countAnswer(s: RatingState | null, now: number): RatingState {
  const day = Math.floor(now / DAY)
  if (!s) return { first: now, answers: 1, days: 1, lastDay: day, asked: 0 }
  return { ...s, answers: s.answers + 1, days: s.days + (day === s.lastDay ? 0 : 1), lastDay: day }
}

/** Whether this is the moment to ask. */
export function shouldAsk(s: RatingState, now: number): boolean {
  if (s.answers < MIN_ANSWERS || s.days < MIN_DAYS || now - s.first < FIRST_AFTER_DAYS * DAY) return false
  return s.asked === 0 || now - s.asked >= AGAIN_AFTER_DAYS * DAY
}

function read(): RatingState | null {
  try {
    const s = JSON.parse(localStorage.getItem(KEY) ?? 'null') as RatingState | null
    return s && [s.first, s.answers, s.days, s.lastDay, s.asked].every((n) => typeof n === 'number') ? s : null
  } catch {
    return null
  }
}

function write(s: RatingState): boolean {
  try {
    localStorage.setItem(KEY, JSON.stringify(s))
    return true
  } catch {
    return false // not remembered: then not asked either, or it would ask every time
  }
}

const Rating = registerPlugin<{ ask: () => Promise<void> }>('Rating')

/** Counts answers and asks when it is time. Returns how to stop. */
export function askForRating(ask: () => Promise<void> = () => Rating.ask(), now: () => number = Date.now): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined
  const onAnswer = () => {
    const s = countAnswer(read(), now())
    if (!write(s) || !shouldAsk(s, now()) || timer !== undefined) return
    timer = setTimeout(() => {
      timer = undefined
      if (document.visibilityState !== 'visible') return
      const cur = read()
      if (!cur || !write({ ...cur, asked: now() })) return
      void ask().catch(() => { /* an app from before the plugin */ })
    }, PAUSE_MS)
  }
  window.addEventListener(ANSWERED_EVENT, onAnswer)
  return () => {
    window.removeEventListener(ANSWERED_EVENT, onAnswer)
    clearTimeout(timer)
  }
}
