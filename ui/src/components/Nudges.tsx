/**
 * The share card's offer at a moment of pride (issue #1178): a strip at the
 * bottom of the window, above the app's status strip, in the banner's edge
 * form — a miniature of the card on the left, the moment as the title,
 * *See the card* and *Not now*. It replaced a text-only toast in the corner
 * that offered the week every Sunday.
 *
 * The rules are lib/shareprompt.ts; the marks are lib/prompts.ts; the one
 * offer slot is lib/nudges.ts. This file reads the figures, rarely:
 *
 * - nothing while no moment may be offered (seven days after the last answer)
 *   or on the phone layout, and nothing in the first FIRST_READ_MS after the
 *   strip mounts, so a start never waits on it;
 * - then `GET /v1/week?period=today` once an hour (the cheapest Week);
 * - `period=all` at most once a local day, kept as a small baseline (the best
 *   day before today, the merged count before today, the days with sessions
 *   in the year card's year) in this browser;
 * - `period=30d` only on a month's last evening, while that month's card is
 *   not answered;
 * - `period=2026` once, when the year card's strip is on screen and that year
 *   was never read, so its card is ready at the click.
 *
 * Each goes through the share sheet's own cache (lib/sharecache.ts), so the
 * sheet opened from the strip draws at once. Everything is the daemon on this
 * computer: nothing leaves it unless the user posts the card (rule 4).
 */
import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { markAnswered, promptAt, usePromptStore, type PromptKind } from '@/lib/prompts'
import { useNudgeSlot } from '@/lib/nudges'
import { useNarrowScreen } from '@/lib/phone'
import { currentStory, fetchStory, lastStory } from '@/lib/sharecache'
import {
  answered, baselineOf, findMoment, localDay, monthEnd, spaced, SPACING_MARKS,
  type Baseline, type Marks, type MomentFacts,
} from '@/lib/shareprompt'
import { Banner, BannerButton, BannerDismiss } from './Banner'
import { PALETTE, type SharePeriod } from './ShareCard'
import { ShareDialog, useShareSheetOpen } from './Share'

export { localDay }

/** How long after mounting the strip first reads anything. */
export const FIRST_READ_MS = 20_000

/** How often today's figures are read while a moment may be offered. */
export const TODAY_EVERY_MS = 60 * 60 * 1000

const BASE_KEY = 'caprock-share-moment-base'

function keptBase(): Baseline | undefined {
  try {
    const v = JSON.parse(localStorage.getItem(BASE_KEY) ?? 'null') as Baseline | null
    return v && typeof v.day === 'string' && typeof v.bestBefore === 'number' && typeof v.mergedBefore === 'number' ? v : undefined
  } catch {
    return undefined
  }
}

function keepBase(b: Baseline) {
  try { localStorage.setItem(BASE_KEY, JSON.stringify(b)) } catch { /* read again tomorrow */ }
}

function readMarks(): Marks {
  const out: Marks = {}
  for (const k of SPACING_MARKS) out[k] = promptAt(k)
  return out
}

/** The card itself, small: its dark ground, the moment's number and a short label. */
export function CardMini({ figure, label }: { figure: number; label: string }) {
  const p = PALETTE.dark
  return (
    <div data-share-mini className="flex h-[48px] w-[84px] items-center gap-1 overflow-hidden rounded-[6px] px-1.5"
      style={{ background: p.bg, color: p.ink, boxShadow: `inset 0 0 0 1px ${p.line}` }}>
      <b className="text-[18px] font-extrabold leading-none tracking-[-0.03em]" style={{ color: p.accent }}>{figure.toLocaleString('en-US')}</b>
      <span className="text-[8.5px] leading-[1.15]">{label}</span>
    </div>
  )
}

export function ShareMoment({ now: fixed, firstReadMs = FIRST_READ_MS }: { now?: number; firstReadMs?: number }) {
  const narrow = useNarrowScreen()
  usePromptStore()
  const now = fixed ?? Date.now()
  const marks = readMarks()
  // Nothing is read while nothing may be offered: within seven days of the
  // last answer, or on a phone.
  const may = !narrow && spaced(now, marks)
  const [facts, setFacts] = useState<MomentFacts>(() => ({ base: keptBase() }))
  const clock = useRef(fixed)
  clock.current = fixed

  useEffect(() => {
    if (!may) return
    let live = true
    const read = async () => {
      const t = clock.current ?? Date.now()
      const day = localDay(t)
      try {
        let base = keptBase()
        let today
        if (!base || base.day !== day) {
          const all = await fetchStory('all')
          today = await fetchStory('today')
          base = baselineOf(all, today, day)
          keepBase(base)
        } else {
          today = await fetchStory('today')
        }
        // The month's count only on its last evening, until its card is answered.
        const probe = monthEnd(t, 1)
        const month = probe && !answered(probe, t, readMarks()) ? await currentStory('30d') : undefined
        if (live) setFacts({ base, today, month })
      } catch { /* no figures, no strip */ }
    }
    const first = window.setTimeout(() => { void read() }, firstReadMs)
    const every = window.setInterval(() => { void read() }, TODAY_EVERY_MS)
    return () => { live = false; window.clearTimeout(first); window.clearInterval(every) }
  }, [may, firstReadMs])

  const shown = may ? findMoment(now, facts, marks) : null
  const mine = useNudgeSlot('share-moment', !!shown)
  const [sheet, setSheet] = useState<SharePeriod | null>(null)
  // The offered card's figures, unless the moment itself was found in them:
  // the year is a period of its own, and its first count took 9 s on a
  // Windows PC (2026-12-27), all of it after the click. Counted once the
  // strip is on screen, the sheet draws at once.
  const ahead = mine ? shown?.period : undefined
  useEffect(() => {
    if (ahead && !lastStory(ahead)) void fetchStory(ahead).catch(() => { /* the sheet asks again and reports it */ })
  }, [ahead])
  const sheetOpen = useShareSheetOpen()
  if (sheet) return createPortal(<ShareDialog initialPeriod={sheet} onClose={() => setSheet(null)} />, document.body)
  if (!mine || !shown || sheetOpen) return null
  const answer = (mark: PromptKind) => markAnswered(mark, fixed ?? Date.now())
  return (
    <Banner
      id="share-moment"
      edge
      role="region"
      label="Share card"
      picture={<CardMini figure={shown.figure} label={shown.label} />}
      title={shown.title}
      line="Make a card of it. It's drawn on this computer; nothing leaves until you post it."
      actions={<>
        <BannerButton onClick={() => { answer(shown.mark); setSheet(shown.period) }} data-share-moment-open>See the card</BannerButton>
        <BannerDismiss onClick={() => answer(shown.mark)} data-share-moment-no>Not now</BannerDismiss>
      </>}
    />
  )
}
