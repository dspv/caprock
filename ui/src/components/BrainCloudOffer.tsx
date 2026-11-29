/**
 * DRAFT, for the owner's approval only: the 2nd Brain Cloud offer (owner,
 * 2026-11-29, translated: "the program stays free; only cloud services are
 * paid", "$4 a month or $36 a year", "a banner and a modal with a link to the
 * landing page"). Nothing here is wired to payment: *Subscribe* does nothing
 * yet. Before this ships, ADR-022 and ADR-119 (which calls the backup free)
 * need their amendment, and the server must keep the promises the owner
 * decided on 2026-11-29: a copy for every day of 30 and sync through the
 * cloud (today it keeps 7 days and 4 weeks, and syncs over ADR-118's link).
 *
 * Owner's verdict on the first draft (2026-11-30, translated): "the banner
 * needs a benefit, a powerful conversion element"; "*How it works* should be
 * a noticeable button — not the main one, but noticeable". So:
 *
 * - **The banner** (the edge strip, beside the Mail strip) leads with the
 *   reader's own count — what their agents learned — and the fear (one
 *   disk), then the benefit and the yearly price in one line. Three controls,
 *   as the ready server's offer the owner approved (2026-11-30): *Details
 *   and price…* (the ellipsis says it opens a dialog, not a purchase),
 *   *Remind me later* (two weeks) and a quiet *Not now* (two months), both kept on the
 *   daemon. The site's page is one click further, from the dialog. It shows
 *   when `brainCloudShown` says so: 2nd Brain holds at least
 *   `BRAIN_CLOUD_MIN_MEMORIES` memories, the cloud copy is neither on nor
 *   waiting for *I saved it*, and neither answer is still running. It holds
 *   the one offer slot (lib/nudges.ts), never on a paired device and never in
 *   the iOS app, which sells nothing (ADR-083).
 * - **The dialog** is big and short: the count as the headline, the bad day
 *   and the rescue side by side, the price with its *Monthly | Yearly*
 *   switch, *Subscribe* and an outlined *How it works*.
 * - **The page link** carries the count in its fragment
 *   (`#memories=1284`), which the browser never sends to a server: the page
 *   reads it on the visitor's own screen and greets them with their number
 *   (rule 4: nothing readable leaves the machine).
 */
import { useState } from 'react'
import { api, isPairedDevice, type BrainBackupStatus } from '@/lib/api'
import { isMacPlatform } from '@/lib/appmode'
import { useApi } from '@/lib/useApi'
import { markAnswered, usePromptDue } from '@/lib/prompts'
import { openExternal, useNudgeSlot } from '@/lib/nudges'
import { sellsHere } from '@/native/platform'
import { extProps } from '@/lib/externalLinks'
import { Banner, BannerButton, BannerDismiss, Fig } from './Banner'
import { UpsellDialog } from './UpsellDialog'

/** DRAFT: the owner's prices (2026-11-29). Must match the payment link once one exists. */
export const BRAIN_CLOUD_PRICE = { month: 4, year: 36 } as const

/** The landing page *How it works* opens. */
export const BRAIN_CLOUD_PAGE = 'https://caprock.dev/brain-cloud/'

/**
 * The page's address with the reader's count in the fragment, which never
 * leaves the browser: the page greets them with their own number.
 */
export function brainCloudPage(memories?: number): string {
  return memories !== undefined && Number.isInteger(memories) && memories > 0 ? `${BRAIN_CLOUD_PAGE}#memories=${memories}` : BRAIN_CLOUD_PAGE
}

/**
 * DRAFT: how much memory makes the offer worth making. A brain of a few dozen
 * memories loses little with the disk; a few hundred are weeks of decisions.
 * A proposal, not a measurement: the owner's brain held 6,373 nodes after
 * 45 days (measured 2026-11-29), so 300 is reached in the first days of
 * real use.
 */
export const BRAIN_CLOUD_MIN_MEMORIES = 300

/** Whether the banner may show, from 2nd Brain's count, the backup's state and the answer. */
export function brainCloudShown(memories: number | undefined, backup: BrainBackupStatus | undefined, due: boolean): boolean {
  if (!due || memories === undefined || !backup) return false
  if (backup.on || backup.pending) return false
  return memories >= BRAIN_CLOUD_MIN_MEMORIES
}

/** What the banner and the dialog call this computer. */
function thisOne(): string {
  return isMacPlatform() ? 'Mac' : 'computer'
}

const fmt = (n: number) => n.toLocaleString('en-US')

export function BrainCloudStrip({ now = Date.now() }: { now?: number }) {
  const here = !isPairedDevice() && sellsHere()
  const later = usePromptDue('brain-cloud-later', now)
  const no = usePromptDue('brain-cloud-no', now)
  const due = later && no
  const brain = useApi(() => api.brainStatus(), [], { live: false, intervalMs: 600_000, active: here && due })
  const backup = useApi(() => api.brainBackup(), [], { live: false, intervalMs: 600_000, active: here && due })
  const [open, setOpen] = useState(false)
  const n = brain.data?.memories
  const mine = useNudgeSlot('brain-cloud', here && brainCloudShown(n, backup.data, due))
  return (
    <>
      {mine && n !== undefined && (
        <Banner
          id="brain-cloud"
          edge
          art="cloud"
          role="region"
          label="2nd Brain Cloud"
          title={<>Your agents learned <Fig>{fmt(n)}</Fig> things. Keep them safe.</>}
          line={<>They live on one disk today. 30 days of encrypted copies, every computer in sync: <b className="font-semibold text-fg">${BRAIN_CLOUD_PRICE.year / 12} a month</b>, billed yearly.</>}
          actions={<>
            <BannerButton onClick={() => setOpen(true)} data-brain-cloud-open>Details and price…</BannerButton>
            <BannerButton kind="ghost" onClick={() => markAnswered('brain-cloud-later', now)} title="Ask again in two weeks" data-brain-cloud-later>Remind me later</BannerButton>
            <BannerDismiss onClick={() => markAnswered('brain-cloud-no', now)} title="Hide this for two months" data-brain-cloud-no>Not now</BannerDismiss>
          </>}
        />
      )}
      {open && <BrainCloudDialog memories={n} onClose={() => setOpen(false)} />}
    </>
  )
}

const stroke = { fill: 'none', stroke: 'currentColor', strokeWidth: 1.8, strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const }

/** A small drawn graph: the reader's memories, as dots and links. */
function Dots({ dim = false }: { dim?: boolean }) {
  const pts: [number, number][] = [[14, 30], [30, 14], [44, 34], [58, 18], [70, 36], [26, 44], [52, 48]]
  const links: [number, number][] = [[0, 1], [1, 2], [2, 3], [3, 4], [0, 5], [5, 2], [2, 6], [6, 4], [1, 3]]
  return (
    <svg width="84" height="58" viewBox="0 0 84 58" aria-hidden className={dim ? 'text-fg-faint' : 'text-accent'}>
      {links.map(([a, b]) => {
        const [x1, y1] = pts[a] ?? [0, 0]
        const [x2, y2] = pts[b] ?? [0, 0]
        return <line key={`${a}-${b}`} x1={x1} y1={y1} x2={x2} y2={y2} stroke="currentColor" strokeWidth="1.2" opacity="0.6" />
      })}
      {pts.map(([x, y]) => <circle key={`${x}-${y}`} cx={x} cy={y} r="3.4" fill="currentColor" />)}
    </svg>
  )
}

/** The bad day and the rescue, side by side, the same size. */
function BeforeAfter({ memories }: { memories?: number }) {
  const count = memories !== undefined ? fmt(memories) : 'All your'
  return (
    <div className="grid grid-cols-2 gap-2.5" data-brain-cloud-picture>
      <figure className="m-0 flex flex-col rounded-[12px] border border-warn/45 bg-warn/[0.06] p-3">
        <p className="m-0 font-mono text-[10.5px] uppercase tracking-[0.14em] text-warn">Today</p>
        <div className="mt-1.5"><Dots dim /></div>
        <p className="m-0 mt-1 text-[14px] font-semibold leading-snug text-fg">{count} memories</p>
        <p className="m-0 mt-1 flex items-center gap-1.5 text-[12.5px] leading-snug text-fg-muted">
          <svg width="14" height="14" viewBox="0 0 16 16" aria-hidden className="flex-none text-warn"><path d="M8 2.5 14 13H2z" {...stroke} /><path d="M8 7v2.6M8 11.4v.1" {...stroke} /></svg>
          One disk, this {thisOne()} only
        </p>
      </figure>
      <figure className="m-0 flex flex-col rounded-[12px] border border-accent/55 bg-accent/[0.07] p-3">
        <p className="m-0 font-mono text-[10.5px] uppercase tracking-[0.14em] text-accent">With 2nd Brain Cloud</p>
        <div className="mt-1.5"><Dots /></div>
        <p className="m-0 mt-1 text-[14px] font-semibold leading-snug text-fg">30 days of copies</p>
        <p className="m-0 mt-1 flex items-center gap-1.5 text-[12.5px] leading-snug text-fg-muted">
          <svg width="14" height="14" viewBox="0 0 16 16" aria-hidden className="flex-none text-ok"><path d="M3.5 8.5 6.5 11.5 12.5 4.5" {...stroke} /></svg>
          Every computer, in sync
        </p>
      </figure>
    </div>
  )
}

type Period = 'month' | 'year'

function PeriodSwitch({ period, onPeriod }: { period: Period; onPeriod: (p: Period) => void }) {
  const opt = (p: Period, label: string) => (
    <button
      type="button"
      role="radio"
      aria-checked={period === p}
      onClick={() => onPeriod(p)}
      data-brain-cloud-period={p}
      className={`rounded-[7px] px-3 py-1 text-[13px] font-medium ${period === p ? 'bg-panel text-fg shadow-[0_0_0_1px_var(--color-border-strong)]' : 'text-fg-muted hover:text-fg'}`}
    >{label}</button>
  )
  return (
    <div role="radiogroup" aria-label="How to pay" className="inline-flex rounded-[9px] bg-panel-2 p-[3px]">
      {opt('month', 'Monthly')}
      {opt('year', 'Yearly')}
    </div>
  )
}

/** The button's words name the charge, like Continue to payment does for a server. */
export function subscribeLabel(period: Period): string {
  return period === 'year' ? `Subscribe · $${BRAIN_CLOUD_PRICE.year} a year` : `Subscribe · $${BRAIN_CLOUD_PRICE.month} a month`
}

export function BrainCloudDialog({ memories, onClose }: { memories?: number; onClose: () => void }) {
  const [period, setPeriod] = useState<Period>('year')
  const perMonth = BRAIN_CLOUD_PRICE.year / 12
  const title = memories !== undefined ? `${fmt(memories)} things your agents learned. Keep every one.` : 'Keep everything your agents learned.'
  return (
    <UpsellDialog
      label="2nd Brain Cloud"
      eyebrow="2nd Brain Cloud"
      title={title}
      big
      onClose={onClose}
      picture={<BeforeAfter memories={memories} />}
      actions={(
        <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2">
          {/* DRAFT: no payment is wired; the owner approves the offer first. */}
          <button type="button" onClick={() => {}} className="shrink-0 rounded-[8px] bg-accent px-4 py-2 text-[14px] font-semibold text-panel" data-brain-cloud-subscribe>
            {subscribeLabel(period)}
          </button>
          <button
            type="button"
            onClick={() => openExternal(brainCloudPage(memories))}
            className="shrink-0 rounded-[8px] border border-accent/55 bg-accent/[0.08] px-3.5 py-[7px] text-[13.5px] font-medium text-fg hover:bg-accent/15"
            data-brain-cloud-more
            {...extProps('caprock.dev/brain-cloud')}
          >
            How it works
          </button>
          <button type="button" onClick={onClose} className="ml-auto text-[12.5px] text-fg-faint underline hover:text-fg">Close</button>
        </span>
      )}
      footer={<span className="text-fg-muted" data-brain-cloud-sends>End-to-end encrypted. Your key never leaves this {thisOne()}; caprock.dev keeps only ciphertext, its size and time.</span>}
    >
      <div className="flex flex-wrap items-end justify-between gap-3 rounded-[12px] border border-border bg-panel-2 px-4 py-3" data-brain-cloud-price>
        <div className="min-w-0">
          <p className="m-0 flex items-baseline gap-1.5">
            <span className="text-[34px] font-semibold leading-none tracking-[-0.03em] text-fg">${period === 'year' ? perMonth : BRAIN_CLOUD_PRICE.month}</span>
            <span className="text-[14px] text-fg-muted">a month</span>
          </p>
          <p className="m-0 mt-1.5 text-[12.5px] text-fg-muted">
            {period === 'year' ? `$${BRAIN_CLOUD_PRICE.year} billed yearly. Cancel any time.` : 'Billed monthly. Cancel any time.'}
          </p>
        </div>
        <PeriodSwitch period={period} onPeriod={setPeriod} />
      </div>
    </UpsellDialog>
  )
}
