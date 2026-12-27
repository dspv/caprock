/**
 * Share these numbers — from anywhere, in one click.
 *
 * One card (owner, 2026-10-25): the Week card (WeekCard.tsx), the same
 * figures in landscape and portrait, from GET /v1/week — GitHub's pull
 * requests where the daemon holds them, hand-run sessions only. It replaced
 * two styles (a canvas "Figures" card led by the plan's multiple and the
 * "Story" card led by PRs), which made the format change the message.
 *
 * What a browser can do with the picture is limited, and the limit shapes
 * the buttons (ShareActions.tsx): the Web Share API hands the file to the
 * operating system's share sheet where it exists; a social site's post box
 * cannot be handed an image, so X, Threads and LinkedIn upload the card to
 * caprock.dev and the post carries its link, whose preview is the card
 * (ADR-086) — or, when that fails, the card goes on the clipboard to paste.
 *
 * The card itself carries `caprock.dev`, so the link travels with the image
 * even when someone posts it without the text.
 */
import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { createPortal } from 'react-dom'
import { useApi } from '@/lib/useApi'
import { api, isPairedDevice, type Week, type WeekProgress } from '@/lib/api'
import { countWords } from '@/lib/countprogress'
import { cardFilename, PERIOD_LABEL, screenLook, type CardLook, type SharePeriod } from './ShareCard'
import { CARD_SIZE, WeekCard, type CardLayout } from './WeekCard'
import { YEAR_CARD_SIZE, YearCard } from './YearCard'
import { YEAR, YEAR_PERIOD, yearCardOpen, yearPostText } from '@/lib/yearcard'
import { Scaled } from './Scaled'
import { renderCardPNG } from '@/lib/cardimage'
import { ShareActions, xPostURL } from './ShareActions'
import { CloseButton, DialogBackdrop } from './Dialog'
import { periodWords, planOf, postText, type CardPlan } from '@/lib/week'
import { currentStory, fetchStory, FRESH_MS, lastStory, warmShare } from '@/lib/sharecache'
import { pause } from '@/lib/drawLimit'
import { dateWords } from '../lib/dateformat'

/** What the desktop app's File → Share Your Figures… dispatches on the page. */
export const SHARE_EVENT = 'caprock:share'

/** The share icon: three dots joined. */
export function ShareGlyph({ size = 12 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <circle cx="18" cy="5" r="3" /><circle cx="6" cy="12" r="3" /><circle cx="18" cy="19" r="3" />
      <path d="M8.6 13.5l6.8 4M15.4 6.5l-6.8 4" />
    </svg>
  )
}

export function ShareButton() {
  const [open, setOpen] = useState(false)
  return (
    <>
      {/* Visible, not loud (owner, 2026-10-10): a tinted pill with the share
        * icon is found without reading the row and does not outshout the
        * figures it shares. */}
      <button
        onClick={() => setOpen(true)}
        // The default card's figures start loading on the way to the click.
        onMouseEnter={warmShare}
        onFocus={warmShare}
        className="inline-flex items-center gap-1.5 rounded-full border border-accent/40 bg-accent/15 px-2.5 py-[3px] text-[12px] font-medium text-accent transition-colors hover:bg-accent/25"
        title="Draw a shareable picture of your figures"
      >
        <ShareGlyph />
        {/* At phone width the glyph alone, so the header's tools keep one row. */}
        <span className="max-sm:sr-only">Share</span>
      </button>
      {open && <ShareDialog onClose={() => setOpen(false)} />}
    </>
  )
}

/**
 * The quiet way in from every tab: a small icon on the sidebar's Today card
 * (owner, 2026-10-25: he works in session tabs and could not find how to
 * share at all). The dialog is portalled, since a fixed sheet inside the
 * sidebar is clipped to it.
 */
export function ShareWeekIcon({ className = '' }: { className?: string }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <button
        type="button"
        data-share-week
        onClick={() => setOpen(true)}
        onMouseEnter={warmShare}
        onFocus={warmShare}
        aria-label="Share your week"
        title="Share your week"
        className={`grid h-5 w-6 shrink-0 place-items-center rounded-[5px] text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-accent ${className}`}
      >
        <ShareGlyph size={11} />
      </button>
      {open && createPortal(<ShareDialog onClose={() => setOpen(false)} />, document.body)}
    </>
  )
}

const LAYOUT_KEY = 'caprock-share-layout'
const LOOK_KEY = 'caprock-share-look'

function remembered<T extends string>(key: string, allowed: readonly T[], fallback: T): T {
  try {
    const v = localStorage.getItem(key) as T | null
    return v && allowed.includes(v) ? v : fallback
  } catch {
    return fallback
  }
}

function remember(key: string, v: string) {
  try { localStorage.setItem(key, v) } catch { /* a remembered choice is a convenience */ }
}

/**
 * Two frames, so a card just given new figures has been laid out before it is
 * captured — or a quarter second, since a window out of sight paints no frames.
 */
const settled = () => Promise.race([
  new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r()))),
  pause(250),
])

/**
 * How long a press waits for the current figures when the card on screen is
 * an earlier reading. A month or all of history can take half a minute to
 * count on a large database (owner's, 2026-10-31: 28 s for *this month*
 * while agents worked), and the press waited all of it under "Drawing…"
 * with every button off. Past this the card goes as it is shown, its corner
 * still saying which reading it is.
 */
export const FIGURES_WAIT_MS = 6000

/**
 * The waits before a failed read is asked again. Caprock restarting under the
 * sheet (an update, a second) cut the count off, and the sheet stayed at
 * "Could not read the figures" until it was closed (Windows, 2026-12-27).
 */
export const READ_AGAIN_MS = [1500, 4000]

/** The period as the progress line says it. */
const PERIOD_WORDS: Record<SharePeriod, string> = {
  today: 'today',
  '7d': 'this week',
  '30d': 'this month',
  all: 'all time',
  '2026': 'your 2026',
}

/**
 * The periods the sheet offers at `now`: the year only from 15 December 2026
 * to the end of January 2027 (lib/yearcard.ts), or when the sheet was opened
 * on it.
 */
export function sharePeriods(now: number, initial: SharePeriod): SharePeriod[] {
  const base: SharePeriod[] = ['today', '7d', '30d', 'all']
  return yearCardOpen(now) || initial === YEAR_PERIOD ? [...base, YEAR_PERIOD] : base
}

// How many share sheets are open, so the share toast steps aside while one
// is (it sat over the sheet's backdrop in the app, 2026-10-25).
let sheetsOpen = 0
const sheetSubs = new Set<() => void>()
function sheetChanged(d: number) { sheetsOpen += d; for (const f of sheetSubs) f() }
/** Whether a share sheet is open anywhere on the page. */
export function useShareSheetOpen(): boolean {
  return useSyncExternalStore((f) => { sheetSubs.add(f); return () => { sheetSubs.delete(f) } }, () => sheetsOpen > 0, () => false)
}

export function ShareDialog({ onClose, initialPeriod = '7d', now }: { onClose: () => void; initialPeriod?: SharePeriod; now?: number }) {
  useEffect(() => { sheetChanged(1); return () => sheetChanged(-1) }, [])
  // Which stretch the card is about. Defaults to the week: a working week is
  // the thing people actually finish and want to show.
  const [period, setPeriod] = useState<SharePeriod>(initialPeriod)
  const [periods] = useState(() => sharePeriods(now ?? Date.now(), initialPeriod))
  // The year is its own card, landscape only (YearCard.tsx).
  const year = period === YEAR_PERIOD
  const [layout, setLayoutState] = useState<CardLayout>(() => remembered(LAYOUT_KEY, ['land', 'port'] as const, 'land'))
  // The ground the card is drawn on: the screen's by default, remembered once
  // chosen. A dark card stands out in a light feed and the paper one matches
  // caprock.dev, so it is the poster's choice, not the dashboard's theme.
  const [look, setLookState] = useState<CardLook>(() => remembered(LOOK_KEY, ['dark', 'paper'] as const, screenLook()))
  const setLook = (l: CardLook) => { setLookState(l); remember(LOOK_KEY, l) }
  const setLayout = (l: CardLayout) => { setLayoutState(l); remember(LAYOUT_KEY, l) }
  // The plan the user stated, for the multiple; the card without it says dollars.
  const [plan, setPlan] = useState<CardPlan | undefined>(undefined)
  useEffect(() => {
    let live = true
    api.settings().then((s) => { if (live) setPlan(planOf(s)) }).catch(() => { /* dollars, then */ })
    return () => { live = false }
  }, [])

  const [story, setStory] = useState<Week | undefined>(undefined)
  // What is on screen is the last reading, and the current one is on its way.
  const [stale, setStale] = useState<number>(0)
  const [failed, setFailed] = useState(false)
  // Try again: the failed read, asked afresh.
  const [tries, setTries] = useState(0)
  const [startedAt, setStartedAt] = useState(() => Date.now())
  const card = useRef<HTMLElement>(null)
  // The post's words: written from the figures until the person edits them,
  // and written afresh when the period changes.
  const [edited, setEdited] = useState<string | undefined>(undefined)
  useEffect(() => { setEdited(undefined) }, [period])

  // The last figures for the period at once, the current ones behind them.
  useEffect(() => {
    let live = true
    const kept = lastStory(period)
    setStory(kept?.value)
    setFailed(false)
    setStartedAt(Date.now())
    if (kept && Date.now() - kept.at < FRESH_MS) { setStale(0); return () => { live = false } }
    setStale(kept ? kept.at : 0)
    let timer: ReturnType<typeof setTimeout> | undefined
    const ask = (n: number) => {
      fetchStory(period)
        .then((w) => { if (live) { setStory(w); setStale(0) } })
        .catch(() => {
          if (!live) return
          const wait = READ_AGAIN_MS[n]
          if (wait !== undefined) { timer = setTimeout(() => ask(n + 1), wait); return }
          setStale(0)
          if (!kept) setFailed(true)
        })
    }
    ask(0)
    return () => { live = false; clearTimeout(timer) }
  }, [period, tries])

  const size = year ? YEAR_CARD_SIZE : CARD_SIZE[layout]
  const fileName = () => cardFilename().replace('caprock-', `caprock-${period}-${size.w}x${size.h}-`)

  /**
   * The image that leaves the machine: what the sheet shows. When the screen
   * shows an earlier reading, this waits for the current one first, saying
   * so on the button, for at most FIGURES_WAIT_MS; still counting then, the
   * card goes as shown.
   */
  const build = async (busy?: (label: string) => void): Promise<Blob | null> => {
    const kept = lastStory(period)
    const current = currentStory(period)
    if (!kept || Date.now() - kept.at >= FRESH_MS) busy?.(`Counting ${PERIOD_WORDS[period]}…`)
    const w = story
      ? await Promise.race([current, pause(FIGURES_WAIT_MS).then(() => undefined)])
      : await current
    if (w) { setStory(w); setStale(0) }
    // The count carries on behind the card and replaces it when it lands.
    else current.catch(() => { /* the sheet already shows the earlier reading */ })
    busy?.('Drawing…')
    await settled()
    if (!card.current) return null
    return renderCardPNG(card.current, size)
  }

  const words = periodWords(period)
  const empty = !!story && story.sessions === 0
  const text = edited ?? ((story && (year ? yearPostText(story) : postText(story, words.when, words.noun))) || xText(period))
  const seg = (on: boolean) => `rounded-[5px] px-2 py-1 text-[12px] transition-colors ${on ? 'bg-panel text-fg font-medium shadow-sm' : 'text-fg-muted hover:text-fg'}`
  const group = 'inline-flex items-center gap-0.5 rounded-md border border-border bg-panel-2 p-0.5'

  return (
    <DialogBackdrop
      onClose={onClose}
      className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/55 px-4 py-[5vh]"
      role="dialog"
      aria-modal="true"
      aria-label="Share your figures"
    >
      <div className="w-[760px] max-w-full rounded-[var(--radius-panel)] border border-border-strong bg-panel shadow-[var(--shadow-panel)]" onClick={(e) => e.stopPropagation()}>
        <header className="flex items-center border-b border-border py-1.5 pl-4 pr-2">
          <h2 className="text-[13px] font-medium text-fg">Share your figures</h2>
          <CloseButton onClick={onClose} className="ml-auto" />
        </header>

        <div className="px-4 py-4 sm:px-5">
          {/* What the card is about, then how it looks: one row of small
            * segmented controls above the picture, so the picture can be big. */}
          <div className="mb-3 flex flex-wrap items-center gap-x-3 gap-y-2">
            <div className={group} role="group" aria-label="Period">
              {periods.map((p) => (
                <button key={p} onClick={() => setPeriod(p)} aria-pressed={period === p} className={seg(period === p)}>
                  {PERIOD_LABEL[p]}
                </button>
              ))}
            </div>
            <div className="ml-auto flex flex-wrap items-center gap-2">
              <div className={group} role="group" aria-label="Card look">
                {(['dark', 'paper'] as CardLook[]).map((l) => (
                  <button key={l} onClick={() => setLook(l)} aria-pressed={look === l} className={seg(look === l)}>
                    {l === 'dark' ? 'Dark' : 'Paper'}
                  </button>
                ))}
              </div>
              {!year && (
                <div className={group} role="group" aria-label="Card size">
                  {(['land', 'port'] as CardLayout[]).map((l) => (
                    <button key={l} onClick={() => setLayout(l)} aria-pressed={layout === l} className={seg(layout === l)}
                      title={`${CARD_SIZE[l].w}×${CARD_SIZE[l].h} PNG`}>
                      {l === 'land' ? 'Landscape' : 'Portrait'}
                    </button>
                  ))}
                </div>
              )}
            </div>
          </div>

          {/* The card, as big as the sheet allows: it is the thing being
            * decided — the buttons only choose where it goes. */}
          <div className="relative mb-4">
            {story && !empty ? (
              <Scaled w={size.w} h={size.h} max={layout === 'port' && !year ? 380 : 718}>
                {year
                  ? <YearCard ref={card} week={story} look={look} />
                  : <WeekCard ref={card} week={story} layout={layout} when={words.when} noun={words.noun} look={look} plan={plan} />}
              </Scaled>
            ) : (
              <div className="mx-auto overflow-hidden rounded-[10px] border border-border bg-panel-2"
                style={{ aspectRatio: `${size.w} / ${size.h}`, maxWidth: layout === 'port' && !year ? 380 : undefined }}>
                {empty ? (
                  <div className="flex h-full items-center justify-center px-6 text-center text-[12px] text-fg-muted">
                    Nothing ran {words.when.replace('— ', '')} on this machine, so there is no card yet.
                  </div>
                ) : failed ? (
                  <div className="flex h-full flex-col items-center justify-center gap-2.5 px-6 text-center text-[12px] text-fg-muted" role="alert">
                    Could not read the figures.
                    <button type="button" onClick={() => setTries((n) => n + 1)}
                      className="rounded-md border border-border-strong px-2.5 py-1 text-[12px] text-fg hover:bg-panel">
                      Try again
                    </button>
                  </div>
                ) : (
                  <Progress period={period} startedAt={startedAt} />
                )}
              </div>
            )}
            {stale > 0 && story && (
              <div className="absolute right-2 top-2 rounded-sm bg-panel/90 px-1.5 py-0.5 text-[10.5px] text-fg-muted shadow-sm" role="status">
                from {dateWords(new Date(stale), [], { hour: '2-digit', minute: '2-digit' })} · updating…
              </div>
            )}
          </div>

          <ShareActions build={build} fileName={fileName} text={text} onText={setEdited}
            disabled={!story || empty} onShared={onClose} />

          {/* True to fact (rule 4): only the three post buttons upload, and
            * a paired device never does (the route is the machine's). */}
          <p className="mt-3 border-t border-border pt-2.5 text-[12px] text-fg-muted">
            {isPairedDevice()
              ? 'Totals only, no names or paths. Drawn on your machine, uploaded nowhere.'
              : 'Totals only, no names or paths. Drawn on your machine; only X, Threads and LinkedIn upload it, to caprock.dev.'}
          </p>
        </div>
      </div>
    </DialogBackdrop>
  )
}

/**
 * The X post before the figures are read. With them, the words carry the
 * counts (postText in lib/week.ts). The words carry no link of their own: a
 * caprock.dev link made X and Threads show the site's dark preview in place
 * of the card the user chose (owner, 2026-10-25). The one link a post gets is
 * the uploaded card's page (ShareActions, ADR-086), whose preview IS the card.
 */
export function xIntent(period: SharePeriod): string {
  return xPostURL(xText(period))
}

/** The post's words while the figures are not there yet. */
export function xText(period: SharePeriod): string {
  if (period === YEAR_PERIOD) return `My year with agents, ${YEAR}, measured on my own machine with Caprock — free and open source.`
  const what = period === 'all' ? 'My coding agents, all time' : `My coding agents ${PERIOD_LABEL[period]}`
  return `${what}, measured on my own machine with Caprock — free and open source.`
}

/** How often the wait asks how far the count is; a count shorter than one asks nothing. */
export const PROGRESS_EVERY_MS = 500

/**
 * What the wait looks like: what is being read, a bar of how much of it, and
 * about how long is left (owner, 2026-12-27: *Drawing your card…* with the
 * seconds ticking said neither). An older Caprock on a linked computer has no
 * such answer: the bar then moves without a share, and the seconds are said.
 */
function Progress({ period, startedAt }: { period: SharePeriod; startedAt: number }) {
  const [now, setNow] = useState(() => Date.now())
  const [at, setAt] = useState<WeekProgress | undefined>(undefined)
  useEffect(() => {
    let live = true
    let asking = false
    const t = setInterval(() => {
      setNow(Date.now())
      if (asking) return
      asking = true
      api.weekProgress(period)
        .then((p) => { if (live) { setAt(p); asking = false } })
        // Left asking: what cannot answer once is not asked again.
        .catch(() => { if (live) setAt(undefined) })
    }, PROGRESS_EVERY_MS)
    return () => { live = false; clearInterval(t) }
  }, [period])
  const w = countWords(at)
  const pct = w.share === undefined ? undefined : Math.round(w.share * 100)
  const secs = Math.floor(Math.max(0, now - startedAt) / 1000)
  return (
    <div className="flex h-full flex-col items-center justify-center gap-2.5 px-6">
      <div className="text-[13px] font-medium text-fg">Counting {PERIOD_WORDS[period]}</div>
      <div role="progressbar" aria-label={`Counting ${PERIOD_WORDS[period]}`} aria-valuemin={0} aria-valuemax={100} aria-valuenow={pct}
        aria-valuetext={[w.step, w.left].filter(Boolean).join(', ')}
        className="h-1.5 w-[360px] max-w-full overflow-hidden rounded-full bg-border">
        <div data-share-bar className={`h-full rounded-full bg-accent transition-[width] duration-500 ${pct === undefined ? 'w-1/4 motion-safe:animate-pulse' : ''}`}
          style={pct === undefined ? undefined : { width: `${pct}%` }} />
      </div>
      <div className="flex w-[360px] max-w-full justify-between gap-3 text-[12px] tabular-nums text-fg-muted">
        <span className="min-w-0">{w.step}</span>
        <span className="shrink-0">{w.left ?? (secs > 0 ? `${secs} s` : '')}</span>
      </div>
    </div>
  )
}

export function ShareCard() {
  // Only whether there is anything to share: no live tick, and the question
  // the panel around it asks, so it shares that request (lib/refresh.ts).
  const h = useApi(() => api.history('all'), [], { intervalMs: 60000, live: false, share: 'history:all' })
  const [open, setOpen] = useState(false)
  const t = h.data?.totals
  if (!t || t.sessions === 0) return null

  return (
    <>
      {/* Opens the dialog rather than downloading on the spot: the dialog is
        * where the card is seen before it leaves, and where the work is
        * announced while it happens. */}
      <button
        onClick={() => setOpen(true)}
        onMouseEnter={warmShare}
        onFocus={warmShare}
        className="rounded-md border border-accent/45 bg-accent/[0.08] px-2.5 py-1 text-[12px] text-accent hover:bg-accent/[0.16]"
        title="Draw a shareable image of these figures"
      >
        Share these numbers
      </button>
      {open && <ShareDialog onClose={() => setOpen(false)} />}
    </>
  )
}
