/**
 * The sidebar's 2nd Brain card (ADR-063), below the projects: the owner's
 * "collapsible block on the left where my second brain is constantly being
 * built" (translated). Named *2nd Brain* everywhere a user reads it (owner,
 * 2026-11-23); identifiers and routes keep `brain`.
 *
 * Unfolded, it is a small copy of the `#/brain` screen's graph
 * (BrainGraphCanvas `mini`, coloured by project as there), so opening the
 * screen shows the same picture, larger (owner, 2026-11-23: the turning orb
 * and the screen's graph were two pictures of one thing). It draws SAMPLE
 * memories that have the whole graph's shape, each project in proportion and
 * in its colour there, and what several of them share (owner, 2026-12-29:
 * the newest thirty, drawn until then, were one project over a count of
 * thousands). The daemon chooses them, so the card reads no large graph; no
 * polling; it re-reads on the brain's live frames as before, and a
 * read that changed nothing drawn keeps the picture as it is. A memory that
 * lands flashes at its place in the accent (with *Show memories moving* on,
 * never under reduced motion). The canvas settles off screen, fades in and
 * then draws nothing until something changes: zero frames at rest, none
 * while the window is hidden. Under it, one figure, *6,462 memories*
 * (brainCountLine), and nothing else — unless something waits on the user:
 * then one short warn line, *Needs an agent* or *Codex failing* (brainNeed),
 * and a click, like anywhere on the card, opens the screen to fix it (owner,
 * 2026-11-30, translated: "that limit shows nothing useful"). The build's
 * progress and *Limit reached* are said on the screen: until 2026-11-30 the
 * card carried them too, and its lines ran onto the row below it. Last, one
 * quiet line for 2nd Brain Cloud (owner, 2026-12-16, translated: "fit our
 * cloud backup offer in harmoniously"; brainCloudCardLine): *Backed up · 2 h
 * ago* when subscribed, *Only on this Mac · Keep a copy in the cloud* where
 * selling is allowed and it is not, which opens the offer's own dialog —
 * one line in the card's small muted type, truncated, never wrapped, and not
 * the one offer slot. Before anything is kept it is the living brain (BrainOrb,
 * `calm`) instead, as the screen's card is.
 *
 * Folded, it is one row: the glyph (a small brain of dots and links,
 * BrainGlyph), *2nd Brain* and a mark for the mode — *12/48* while it
 * builds, a check when up to date, a dot otherwise — with the mode and the
 * count in words in its tooltip (owner, 2026-11-30: beside the faces the
 * words were cut to "Up to d…"). The chevron folds and unfolds it, remembered in this
 * browser (lib/sidebarAccordion).
 *
 * It sits under the list, above the sidebar's footer, never inside the
 * list's scroll (owner, 2026-10-15: with a long list of sessions the status
 * line under the picture was cut off by the footer). When the list and the
 * card do not both fit, the card gives way first — it shrinks twenty times
 * as readily as the list (`shrink-[20]`), and inside it only the picture
 * does, from 120px down to 64px — and the list scrolls above it; the count
 * never shrinks and is always whole. In a window under 640px tall the
 * picture is not drawn at all (`[@media(max-height:640px)]`), so the heading
 * and the count are all the card takes and the list keeps its room. The
 * off-and-empty banner, taller, scrolls inside its own share instead.
 *
 * Folded by default (owner, 2026-10-15, translated: "compact but
 * interactive, not grabbing attention"): one quiet row in muted colours — a
 * small static glyph, *2nd Brain* and its mark, or while it builds *2nd
 * Brain 12/48* (the session being read of all in reach) over a 2px bar. The glyph is the only thing that
 * moves, a slow pulse, and only while a read actually runs. The row lights up a
 * little on hover, in place; a click opens the screen; the chevron unfolds
 * the picture upward, so it points up while folded and down while open.
 * A fold the viewer saved is kept: only the default changed.
 *
 * The whole card is one way into `#/brain` (owner, 2026-10-15: "the whole
 * block as an interactive element"): a click anywhere, or Enter or Space,
 * opens the screen; it takes focus and lights up on hover. The chevron and
 * *How it works* keep their own jobs and stop the click there.
 *
 * Before anything is built and while it is off, it is the banner instead:
 * the agents feeding the brain (BrainHero), *Free*, *One memory for all your
 * agents*, *Start building* and *How it works*. *Start building* runs nothing
 * here: it opens the screen, where the one-click start sits with its one
 * line and Details (rule 4) — the consent in this narrow column was
 * unreadable (owner, 2026-10-15).
 *
 * Memories moving (BrainArrivals; Settings → 2nd Brain, *Show memories
 * moving*): a read's memories leave its session as one silver wisp and
 * settle on the card's glyph with a ripple and *+N*; memories handed to a
 * new session leave the glyph for its tab.
 *
 * The faces on the folded row are the agents whose sessions were read in
 * the last 24 hours (readFaces), each with its count of sessions read; the
 * one being read now glows softly, and each says so in plain words on hover
 * (*Claude Code: 16 sessions read into 2nd Brain in the last 24 hours*).
 */
import { useMemo, useRef, useState, type KeyboardEvent, type MouseEvent, type ReactNode } from 'react'
import type { BrainAutoStatus } from '@/lib/api'
import { brainActivity, brainCountLine, brainMode, brainNeed, brainRowMark, brainState, isBuilding, isEntity, useBrainGraph, useBrainLanded, useBrainStatus, type BrainRowMark } from '@/lib/brain'
import { useNow } from '@/lib/useNow'
import { agentsLine, BRAIN_HEADLINE, BrainHero, faceWords, FreePill, readFaces, useAgentsUsed, type ReadFace } from './BrainAgents'
import { Body, characterFor } from './Characters'
import { useSessionFace } from '@/lib/faces'
import { indexGraph } from '@/lib/brainview'
import { BrainOrb } from './BrainOrb'
import { BrainGraphCanvas } from './BrainGraphCanvas'
import { ChevronIcon } from './AppIcons'
import { BrainGlyph } from './BrainDrop'
import { SecondBrainModal } from './SecondBrainModal'
import { BrainArrivals } from './BrainArrivals'
import { BrainCloudCardLineView, BrainCloudDialog, brainCloudCardLine } from './BrainCloudOffer'
import { api, isPairedDevice } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { sellsHere } from '@/native/platform'
import { setBrainFold, useBrainFold } from '@/lib/sidebarAccordion'
import './BrainLive.css'

/** How many memories the picture draws: as many as 120px keeps apart. */
const SAMPLE = 60
/** What a daemon older than `sample` gives instead: its newest. */
const NEWEST = 30
/** The picture's box: 120px, giving way down to 64px, and not drawn in a window under 640px tall. */
const PICTURE = 'h-[120px] min-h-[64px] shrink [@media(max-height:640px)]:hidden'

/**
 * The unfolded card's floor: the heading, a 64px picture and the count, plus
 * one line each for a need and 2nd Brain Cloud's line; under 640px tall,
 * without the picture.
 */
function floor(need: boolean, cloud: boolean): string {
  const lines = (need ? 1 : 0) + (cloud ? 1 : 0)
  return ['min-h-[136px] [@media(max-height:640px)]:min-h-[66px]', 'min-h-[156px] [@media(max-height:640px)]:min-h-[88px]', 'min-h-[176px] [@media(max-height:640px)]:min-h-[108px]'][lines]!
}

/** A click on something inside the card that has a job of its own: do it, and go no further. */
function own(fn: () => void) {
  return (e: MouseEvent) => { e.stopPropagation(); fn() }
}

export function BrainSidebar({ onOpen, working = 0 }: { onOpen: (hash: string) => void; working?: number }) {
  const { status } = useBrainStatus()
  // Kept in this browser (lib/sidebarAccordion).
  const fold = useBrainFold()
  const [how, setHow] = useState(false)
  // Where a thought arriving lands (BrainArrivals).
  const block = useRef<HTMLDivElement>(null)
  // Folded unless this viewer unfolded it (owner, 2026-10-15).
  const open = fold ? fold === 'open' : false
  const { graph } = useBrainGraph({ limit: NEWEST, sample: SAMPLE }, 600)
  const landed = useBrainLanded()
  const now = useNow(60_000)
  // A read that changed nothing drawn (most brain frames are progress) keeps
  // the same graph object, so the picture is not laid out again.
  const sig = graph ? `${graph.nodes.map((n) => n.id).join(',')}|${graph.edges.length}` : ''
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const picture = useMemo(() => graph, [sig])
  const tint = useMemo(() => (picture ? indexGraph(picture).colorOf : undefined), [picture])
  const toggle = () => setBrainFold(!open)
  // 2nd Brain Cloud's line under the count (BrainCloudOffer): asked again
  // every ten minutes while the card is unfolded, and when the dialog
  // closes. It sends nothing; the dialog is the offer's own.
  const [cloudOpen, setCloudOpen] = useState(false)
  const backup = useApi(() => api.brainBackup(), [], { live: false, intervalMs: 600_000, active: open && !!status })
  if (!status) return null
  const auto = status.auto
  const faces = readFaces(auto)
  const memories = (graph?.nodes ?? []).filter((n) => !isEntity(n.kind)).sort((a, b) => b.created_at - a.created_at)
  const { mode, metric, active } = brainMode(status)
  const building = isBuilding(auto)
  // Actually reading right now, not just with sessions queued: the glyph's pulse.
  const reading = active && !!(auto?.reading || auto?.running)
  // The folded row: *2nd Brain* and a mark — while it builds the session
  // being read of all in reach (*12/48*) over a thin bar, a check when up to
  // date, a dot otherwise (brainRowMark). The mode and the count in words
  // are its tooltip: beside the faces, *2nd Brain · Up to date · 140* was cut
  // to "Up to d…" at the sidebar's 260px (owner, 2026-11-30).
  const notes = status.notes ? `${status.notes} ${status.notes === 1 ? 'note' : 'notes'}` : ''
  const countWords = [status.memories > 0 ? `${status.memories} ${status.memories === 1 ? 'memory' : 'memories'}` : '', notes].filter(Boolean).join(' · ')
  const state = brainState(auto, now)
  const mark = brainRowMark(mode, active, state.n, state.m)
  const rowTitle = active ? `${state.word} · ${state.detail}${auto?.reading?.title ? ` — ${auto.reading.title}` : ''}` : ['2nd Brain', mode, countWords].filter(Boolean).join(' · ')
  const banner = status.memories === 0 && !status.notes && !auto?.on
  const need = brainNeed(mode)
  const cloud = brainCloudCardLine(backup.data, !isPairedDevice() && sellsHere(), now)
  const go = () => onOpen('#/brain')
  const onKey = (e: KeyboardEvent) => {
    if (e.target !== e.currentTarget) return
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      go()
    }
  }
  const chevron = (
    <button
      type="button"
      onClick={own(toggle)}
      aria-expanded={open}
      aria-label={open ? 'Fold 2nd Brain' : 'Unfold 2nd Brain'}
      className="flex h-[20px] w-[20px] shrink-0 items-center justify-center rounded-[5px] text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-fg"
    >
      <span className={`flex transition-transform motion-reduce:transition-none ${open ? 'rotate-90' : '-rotate-90'}`} aria-hidden>
        <ChevronIcon size={10} />
      </span>
    </button>
  )
  const howLink = (
    <button type="button" onClick={own(() => setHow(true))} className="px-1.5 text-[12px] text-fg-muted hover:text-fg hover:underline">
      How it works
    </button>
  )
  return (
    // Under the list and above the footer, never in the list's scroll. It
    // gives way before the list does, down to a floor that still holds the
    // heading, a 64px picture, the count and a need (or a scrolled banner);
    // folded it is one row and does not shrink at all. Nothing in it is
    // ever drawn outside it (`overflow-hidden`): until 2026-11-30 its lines
    // ran past that floor onto the row below (owner, translated: "look how
    // crooked this renders").
    <section
      className={`flex flex-col overflow-hidden border-t border-[var(--app-hairline)] px-2 pb-1 pt-1 ${open ? `shrink-[20] ${banner ? 'min-h-[140px]' : floor(!!need, !!cloud)}` : 'shrink-0'}`}
      aria-label="2nd Brain"
      data-brain-sidebar
      data-brain-fold={open ? 'open' : 'closed'}
    >
      <div
        ref={block}
        role="link"
        tabIndex={0}
        aria-label={`Open 2nd Brain — ${mode}${metric ? `, ${metric}` : ''}`}
        onClick={go}
        onKeyDown={onKey}
        className="mx-0.5 flex min-h-0 cursor-pointer flex-col rounded-[10px] outline-none transition-colors duration-150 hover:bg-[var(--app-row-hover)] focus-visible:ring-2 focus-visible:ring-accent/60 motion-reduce:transition-none"
        data-brain-block
      >
        {open ? (
          <div className="flex h-[28px] shrink-0 items-center gap-1.5 px-1.5 pt-1.5">
            <h2 className="flex min-w-0 flex-1 items-center gap-1.5 text-[11px] font-semibold uppercase tracking-[0.07em] text-fg-muted">
              <span className="flex shrink-0" data-brain-glyph="still"><BrainGlyph size={14} /></span>
              <span className="truncate">2nd Brain</span>
            </h2>
            {chevron}
          </div>
        ) : (
          // Folded: one quiet row — the glyph (pulsing slowly only while a
          // read runs) and the mode in words, muted.
          <div className="relative flex h-[30px] min-w-0 shrink-0 items-center gap-1.5 px-1.5" data-brain-row>
            <h2 className="sr-only">2nd Brain</h2>
            <span className={`flex shrink-0 text-fg-faint ${reading ? 'brain-glyph-reading' : ''}`} data-brain-glyph={reading ? 'reading' : 'still'}><BrainGlyph size={14} /></span>
            {/* *2nd Brain* and a mark, never the mode in words: beside the
              * faces those were cut to "Up to d…" (owner, 2026-11-30). */}
            <span className="flex min-w-0 flex-1 items-center gap-1.5 text-[12px] text-fg-muted" data-brain-mode title={rowTitle}>
              <span className="shrink-0 whitespace-nowrap">2nd Brain</span>
              <RowMark mark={mark} />
            </span>
            {faces.length > 0 && <ReadFaces faces={faces} />}
            {chevron}
            {building && state.share !== null && (
              // A hairline of progress under the row: sessions read of all in reach.
              <span className="absolute inset-x-1.5 bottom-[2px] h-[2px] overflow-hidden rounded-full bg-[color-mix(in_srgb,var(--color-fg-muted)_16%,transparent)]"
                role="progressbar" aria-label="Sessions read" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(state.share * 100)} data-brain-row-bar>
                <span className="block h-full rounded-full bg-accent/70 transition-[width] duration-700 motion-reduce:transition-none" style={{ width: `${Math.round(state.share * 100)}%` }} />
              </span>
            )}
          </div>
        )}
        {open && (
          banner ? (
            <div className="app-scroll min-h-0 overflow-y-auto px-1 pb-1.5 pt-1" data-brain-banner-box>
              <Banner auto={auto} onStart={go} howLink={howLink} />
            </div>
          ) : (
            <div className="flex min-h-0 min-w-0 flex-col gap-1 px-1 pb-2" data-brain-card>
              {picture && memories.length > 0 ? (
                // The screen's graph, small: SAMPLE memories in its
                // proportions, coloured by project as on #/brain.
                <BrainGraphCanvas
                  graph={picture}
                  mini
                  tint={tint}
                  className={`w-full ${PICTURE}`}
                  ariaLabel={`2nd Brain graph: ${memories.length < (graph?.total ?? 0) ? `${memories.length} of ${graph!.total.toLocaleString('en-US')} memories, each project in proportion` : `${memories.length} ${memories.length === 1 ? 'memory' : 'memories'}`} — ${mode}`}
                />
              ) : !graph && status.memories > 0 ? (
                // The graph is on its way: its room, held, so nothing jumps.
                <div className={PICTURE} aria-hidden data-brain-picture-wait />
              ) : (
                // Nothing kept yet: the living brain, as on the screen's card.
                <BrainOrb
                  kinds={memories.map((n) => n.kind)}
                  count={status.memories}
                  agents={faces.map((f) => f.agent)}
                  lit={faces.find((f) => f.now)?.agent}
                  activity={brainActivity(auto)}
                  landed={landed}
                  working={working}
                  calm
                  className={PICTURE}
                  ariaLabel={`2nd Brain: ${mode}`}
                />
              )}
              {/* One figure, and a need only when one waits on the user
                * (owner, 2026-11-30): the build's progress, the daily
                * limit and the backup are the screen's to say. */}
              <p className="min-w-0 shrink-0 px-1.5 text-[12.5px] leading-snug text-fg" data-brain-count-line>
                {(() => {
                  // The figure in the numbers' face, the word in the text's.
                  const [figure, ...word] = brainCountLine(status.memories, status.notes ?? 0).split(' ')
                  return <><span className="num font-medium">{figure}</span> <span className="text-fg-muted">{word.join(' ')}</span></>
                })()}
              </p>
              {need && (
                <p className="flex min-w-0 shrink-0 items-center gap-1.5 px-1.5 text-[11.5px] leading-snug text-warn" data-brain-need title={`${need}: open 2nd Brain to fix it`}>
                  <span className="h-[6px] w-[6px] shrink-0 rounded-full bg-warn" aria-hidden />
                  <span className="min-w-0 [overflow-wrap:anywhere]">{need}</span>
                </p>
              )}
              {/* 2nd Brain Cloud, one quiet line (owner, 2026-12-16): status,
                * not a nag, never the one offer slot. */}
              {cloud && <BrainCloudCardLineView line={cloud} onOffer={() => setCloudOpen(true)} onSettings={() => onOpen('#/settings/brain')} />}
            </div>
          )
        )}
      </div>
      {cloudOpen && <BrainCloudDialog memories={status.memories} backupOn={!!backup.data?.on} onClose={() => { setCloudOpen(false); backup.refresh() }} />}
      {how && <SecondBrainModal onOpen={go} onClose={() => setHow(false)} />}
      <BrainArrivals card={block} />
    </section>
  )
}

/**
 * The agents read in the last 24 hours, as small faces, each with a quiet
 * count of its sessions read (owner, 2026-10-22: "show the actual current
 * numbers"); the one read now glows (BrainLive.css).
 */
function ReadFaces({ faces }: { faces: ReadFace[] }) {
  const claudeFace = useSessionFace(undefined)
  return (
    <span className="flex shrink-0 items-center gap-[5px]" data-brain-faces>
      {faces.map((f) => {
        const words = faceWords(f)
        return (
          <span key={f.agent} className="flex items-center gap-[2px]" title={words} aria-label={words} role="img" data-brain-face-item={f.agent}>
            <span className="brain-face" data-brain-face={f.agent} data-lit={f.now ? '' : undefined}>
              <svg viewBox="0 0 80 80" aria-hidden className="h-[13px] w-[13px]">
                <g transform="translate(9 6) scale(0.78)">
                  <Body who={characterFor(f.agent)} face={f.agent === 'claude' ? claudeFace : undefined} />
                </g>
              </svg>
            </span>
            {f.sessions > 0 && <span className="num text-[10.5px] leading-none text-fg-faint" aria-hidden data-brain-face-count>{f.sessions}</span>}
          </span>
        )
      })}
    </span>
  )
}

/** The folded row's mark after *2nd Brain* (brainRowMark). */
function RowMark({ mark }: { mark: BrainRowMark }) {
  switch (mark.kind) {
    case 'progress':
      return <span className="num shrink-0 whitespace-nowrap text-[11.5px]" data-brain-row-mark="progress">{mark.text}</span>
    case 'busy':
      return <span className="shrink-0" aria-hidden data-brain-row-mark="busy">…</span>
    case 'ok':
      return (
        <svg viewBox="0 0 12 12" className="h-[11px] w-[11px] shrink-0 text-accent/80" aria-hidden data-brain-row-mark="ok">
          <path d="M2.5 6.4 5 8.8 9.6 3.4" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      )
    case 'warn':
      return <span className="h-[6px] w-[6px] shrink-0 rounded-full bg-warn" aria-hidden data-brain-row-mark="warn" />
    default:
      return <span className="h-[6px] w-[6px] shrink-0 rounded-full bg-fg-faint" aria-hidden data-brain-row-mark="off" />
  }
}

/**
 * Off and empty: the agents this user runs feeding one brain (BrainHero),
 * *Free*, the headline, a line naming those agents, *Start building* (it
 * opens the screen) and *How it works*.
 */
function Banner({ auto, onStart, howLink }: { auto?: BrainAutoStatus; onStart: () => void; howLink: ReactNode }) {
  const agents = useAgentsUsed()
  return (
    <div
      className="grid min-w-0 grid-cols-[minmax(0,1fr)] justify-items-center gap-1.5 rounded-[10px] border border-[var(--app-hairline)] bg-[var(--app-row-hover)] px-1.5 pb-2.5 pt-2 text-center"
      data-brain-banner="off"
    >
      <BrainHero agents={agents} className="h-auto w-full max-w-[280px]" />
      <FreePill className="mt-0.5" />
      <p className="px-1 text-[13.5px] font-semibold leading-snug text-balance text-fg" data-brain-headline>{BRAIN_HEADLINE}</p>
      <p className="-mt-1 px-1.5 text-[12px] leading-snug text-balance text-fg-muted" data-brain-agents-line>{agentsLine(agents)}</p>
      <div className="flex min-w-0 flex-wrap items-center justify-center gap-x-1 gap-y-1 px-1.5">
        {auto && (
          <button
            type="button"
            onClick={own(onStart)}
            className="mr-1 rounded-[6px] bg-accent px-2.5 py-1 text-[12.5px] font-medium text-panel hover:bg-accent-strong"
          >
            Start building
          </button>
        )}
        {howLink}
      </div>
    </div>
  )
}
