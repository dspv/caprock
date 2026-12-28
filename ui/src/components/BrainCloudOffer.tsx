/**
 * The 2nd Brain Cloud offer (owner, 2026-11-29, translated: "the program
 * stays free; only cloud services are paid", "$4 a month or $36 a year", "a
 * banner and a modal with a link to the landing page"; approved 2026-11-30).
 * ADR-119 as amended 2026-11-30 is the decision; ADR-022 is amended the same
 * day.
 *
 * - **The banner** (the edge strip, beside the Mail strip) leads with the
 *   reader's own count — what their agents learned — and the fear (one
 *   disk), then the benefit and the yearly price in one line. Three controls,
 *   as the ready server's offer the owner approved (2026-11-30): *Details
 *   and price…* (the ellipsis says it opens a dialog, not a purchase),
 *   *Remind me later* (two weeks) and a quiet *Not now* (two months), both
 *   kept on the daemon. It shows when `brainCloudShown` says so: 2nd Brain
 *   holds at least `BRAIN_CLOUD_MIN_MEMORIES` memories, 2nd Brain Cloud is
 *   neither active nor awaiting a payment just made, and neither answer is
 *   still running. It holds the one offer slot (lib/nudges.ts), never on a
 *   paired device and never in the iOS app, which sells nothing (ADR-083).
 * - **The dialog** is big and short: the count as the headline, the bad day
 *   and the rescue side by side, the price with its *Monthly | Yearly*
 *   switch, *Subscribe* and an outlined *How it works*. *Subscribe* asks the
 *   daemon for the payment link (it carries only a hash of a token made on
 *   this computer), opens it in the browser and then asks the daemon every
 *   few seconds, which asks caprock.dev, until the subscription is active.
 * - **The card's line** (brainCloudCardLine, on the sidebar's 2nd Brain card
 *   under its count): status, not a nag — *Backed up · 2 h ago* when
 *   subscribed, *Only on this Mac · Keep a copy in the cloud* (opening this
 *   dialog) where selling is allowed. It ignores the banner's answers and its
 *   minimum count, and never takes the offer slot.
 * - **The page link** carries the count in its fragment
 *   (`#memories=1284`), which the browser never sends to a server: the page
 *   reads it on the visitor's own screen and greets them with their number
 *   (rule 4: nothing readable leaves the machine).
 */
import { useCallback, useEffect, useRef, useState, type MouseEvent } from 'react'
import { api, errText, isPairedDevice, type BrainBackupStatus } from '@/lib/api'
import { fmtAgo } from '@/lib/format'
import { isMacPlatform } from '@/lib/appmode'
import { useApi } from '@/lib/useApi'
import { markAnswered, usePromptDue } from '@/lib/prompts'
import { openExternal, useNudgeSlot } from '@/lib/nudges'
import { sellsHere } from '@/native/platform'
import { extProps } from '@/lib/externalLinks'
import { Banner, BannerButton, BannerDismiss, Fig } from './Banner'
import { UpsellDialog } from './UpsellDialog'

/** The owner's prices (2026-11-29): the Stripe payment links charge these. */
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
 * How much memory makes the offer worth making. A brain of a few dozen
 * memories loses little with the disk; a few hundred are weeks of decisions.
 * A proposal, not a measurement: the owner's brain held 6,373 nodes after
 * 45 days (measured 2026-11-29), so 300 is reached in the first days of
 * real use.
 */
export const BRAIN_CLOUD_MIN_MEMORIES = 300

/**
 * Whether the banner may show, from 2nd Brain's count, the backup's state and
 * the answer. A backup switched on without 2nd Brain Cloud (turned on while
 * it was free) still gets the offer: nothing is uploaded until it is paid.
 */
export function brainCloudShown(memories: number | undefined, backup: BrainBackupStatus | undefined, due: boolean): boolean {
  if (!due || memories === undefined || !backup) return false
  if (backup.pending || backup.cloud?.active || backup.cloud?.waiting) return false
  return memories >= BRAIN_CLOUD_MIN_MEMORIES
}

/** How often the dialog asks whether the payment arrived, and for how long. */
export const CHECKOUT_POLL_MS = 4000
export const CHECKOUT_POLL_FOR_MS = 15 * 60_000

export type CheckoutPhase = 'idle' | 'opening' | 'waiting' | 'active'

/**
 * Subscribe and wait: the payment link from the daemon, opened in the
 * browser, then the daemon asked every CHECKOUT_POLL_MS until caprock.dev
 * says the subscription is active, for at most CHECKOUT_POLL_FOR_MS.
 */
export function useBrainCloudCheckout(onActive?: (st: BrainBackupStatus) => void) {
  const [phase, setPhase] = useState<CheckoutPhase>('idle')
  const [payUrl, setPayUrl] = useState('')
  const [err, setErr] = useState('')
  const [status, setStatus] = useState<BrainBackupStatus | null>(null)
  const since = useRef(0)
  const done = useRef(onActive)
  done.current = onActive
  const subscribe = useCallback((period: Period) => {
    setErr('')
    setPhase('opening')
    api.brainCloudSubscribe(period).then((r) => {
      setPayUrl(r.url)
      setStatus(r.status)
      since.current = Date.now()
      setPhase('waiting')
      openExternal(r.url)
    }, (e: unknown) => { setErr(errText(e)); setPhase('idle') })
  }, [])
  const check = useCallback(() => api.brainCloudRefresh().then((st) => {
    setStatus(st)
    if (st.cloud?.active) { setPhase('active'); done.current?.(st) }
  }, () => {}), [])
  useEffect(() => {
    if (phase !== 'waiting') return
    const t = window.setInterval(() => {
      if (Date.now() - since.current > CHECKOUT_POLL_FOR_MS) { setPhase('idle'); return }
      void check()
    }, CHECKOUT_POLL_MS)
    return () => window.clearInterval(t)
  }, [phase, check])
  return { phase, payUrl, err, status, subscribe, check }
}

/** What the banner, the dialog and the card's line call this computer. */
export function thisOne(): string {
  return isMacPlatform() ? 'Mac' : 'computer'
}

const fmt = (n: number) => n.toLocaleString('en-US')

/**
 * The 2nd Brain card's quiet line under its count (owner, 2026-12-16,
 * translated: "fit our cloud backup offer in harmoniously"). Status, not a
 * nag: it ignores the banner's *Remind me later* and *Not now*, needs no
 * minimum count and never takes the one offer slot (lib/nudges.ts).
 *
 * - **Subscribed**: *Backed up · 2 h ago* (the last copy), with an ok dot;
 *   *Backup on · first copy soon* before the first; a failed try newer than
 *   the last copy, *Backup failed · see Settings*; the backup not turned on
 *   yet, *2nd Brain Cloud · turn on the backup*.
 * - **Not subscribed, where selling is allowed** (`sells`: not a paired
 *   device, not the iOS app): *Only on this Mac ·* and *Keep a copy in the
 *   cloud*, which opens the dialog; after Subscribe, *Waiting for the
 *   payment…*.
 * - Otherwise, and for a daemon that reports no `cloud`: nothing.
 */
export type BrainCloudCardLine =
  | { kind: 'offer'; lead: string; action: string }
  | { kind: 'ok' | 'warn' | 'quiet' | 'waiting'; text: string }

export function brainCloudCardLine(st: BrainBackupStatus | undefined, sells: boolean, now = Date.now()): BrainCloudCardLine | null {
  const c = st?.cloud
  if (!st || !c) return null
  if (c.active) {
    if (!st.on) return { kind: 'quiet', text: st.pending ? '2nd Brain Cloud · finish the backup' : '2nd Brain Cloud · turn on the backup' }
    if (st.error && st.error_at && (!st.last_at || st.error_at > st.last_at)) return { kind: 'warn', text: 'Backup failed · see Settings' }
    if (!st.last_at) return { kind: 'ok', text: 'Backup on · first copy soon' }
    const ago = fmtAgo(st.last_at, now)
    return { kind: 'ok', text: `Backed up · ${ago === 'now' ? 'just now' : ago.replace(/^(\d+)([smhd]) ago$/, '$1 $2 ago')}` }
  }
  if (!sells) return null
  if (c.waiting) return { kind: 'waiting', text: 'Waiting for the payment…' }
  return { kind: 'offer', lead: `Only on this ${thisOne()}`, action: 'Keep a copy in the cloud' }
}

/**
 * The line itself, in the card's small muted type: one line that truncates,
 * never wraps. `onOffer` opens the dialog; `onSettings` opens Settings → 2nd
 * Brain at the backup. Both stop the click there: the card is a link.
 */
export function BrainCloudCardLineView({ line, onOffer, onSettings }: { line: BrainCloudCardLine; onOffer: () => void; onSettings: () => void }) {
  const stop = (fn: () => void) => (e: MouseEvent) => { e.stopPropagation(); fn() }
  const base = 'flex min-w-0 shrink-0 items-center gap-1.5 whitespace-nowrap px-1.5 text-[11.5px] leading-snug text-fg-muted'
  if (line.kind === 'offer') {
    return (
      <p className={base} data-brain-cloud-card-line="offer" title={`${line.lead}. ${line.action}: 2nd Brain Cloud`}>
        <span className="min-w-0 shrink-[3] truncate">{line.lead} ·</span>
        <button type="button" onClick={stop(onOffer)} className="min-w-0 truncate text-accent hover:underline" data-brain-cloud-card-offer>{line.action}</button>
      </p>
    )
  }
  if (line.kind === 'waiting') {
    return <p className={base} role="status" data-brain-cloud-card-line="waiting"><span className="min-w-0 truncate">{line.text}</span></p>
  }
  const dot = line.kind === 'ok' ? 'bg-ok' : line.kind === 'warn' ? 'bg-warn' : 'bg-fg-faint'
  return (
    <p className={base} data-brain-cloud-card-line={line.kind}>
      <button type="button" onClick={stop(onSettings)} title="2nd Brain Cloud: open the backup in Settings" className={`flex min-w-0 items-center gap-1.5 hover:text-fg ${line.kind === 'warn' ? 'text-warn' : ''}`} data-brain-cloud-card-settings>
        <span className={`h-[6px] w-[6px] shrink-0 rounded-full ${dot}`} aria-hidden />
        <span className="min-w-0 truncate">{line.text}</span>
      </button>
    </p>
  )
}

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
          line={<>They live on one disk today. 30 days of encrypted copies, every computer in sync, <b className="font-semibold text-fg">from ${BRAIN_CLOUD_PRICE.year / 12} a month</b>.</>}
          actions={<>
            <BannerButton onClick={() => setOpen(true)} data-brain-cloud-open>Details and price…</BannerButton>
            <BannerButton kind="ghost" onClick={() => markAnswered('brain-cloud-later', now)} title="Ask again in two weeks" data-brain-cloud-later>Remind me later</BannerButton>
            <BannerDismiss onClick={() => markAnswered('brain-cloud-no', now)} title="Hide this for two months" data-brain-cloud-no>Not now</BannerDismiss>
          </>}
        />
      )}
      {open && <BrainCloudDialog memories={n} backupOn={!!backup.data?.on} onClose={() => { setOpen(false); backup.refresh() }} />}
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

export function BrainCloudDialog({ memories, backupOn = false, startPeriod = 'year', onClose }: { memories?: number; backupOn?: boolean; startPeriod?: Period; onClose: () => void }) {
  const [period, setPeriod] = useState<Period>(startPeriod)
  const co = useBrainCloudCheckout()
  const perMonth = BRAIN_CLOUD_PRICE.year / 12
  const title = co.phase === 'active'
    ? '2nd Brain Cloud is on.'
    : memories !== undefined ? `${fmt(memories)} things your agents learned. Keep every one.` : 'Keep everything your agents learned.'
  const on = co.phase === 'active' ? (co.status?.on ?? backupOn) : backupOn
  return (
    <UpsellDialog
      label="2nd Brain Cloud"
      eyebrow="2nd Brain Cloud"
      title={title}
      big
      onClose={onClose}
      picture={<BeforeAfter memories={memories} />}
      actions={co.phase === 'active' ? (
        <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2" data-brain-cloud-active>
          {on
            ? <span className="text-[13.5px] text-fg">Daily encrypted copies and sync between your computers start within minutes.</span>
            : <a href="#/settings/brain" onClick={onClose} className="shrink-0 rounded-[8px] bg-accent px-4 py-2 text-[14px] font-semibold text-panel" data-brain-cloud-settings>Turn on the backup in Settings → 2nd Brain</a>}
          <button type="button" onClick={onClose} className="ml-auto text-[12.5px] text-fg-faint underline hover:text-fg">Close</button>
        </span>
      ) : (
        <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2">
          <button type="button" disabled={co.phase === 'opening'} onClick={() => co.subscribe(period)} className="shrink-0 rounded-[8px] bg-accent px-4 py-2 text-[14px] font-semibold text-panel disabled:opacity-60" data-brain-cloud-subscribe>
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
      footer={
        <ul className="m-0 list-disc space-y-0.5 pl-4 text-fg-muted" data-brain-cloud-sends>
          <li>Encrypted on this {thisOne()}; the key never leaves it.</li>
          <li>caprock.dev keeps only ciphertext and never links it to your payment.</li>
          <li>Stripe knows your email, for billing only.</li>
          <li>Cancel any time; your copies stay at least 30 days.</li>
        </ul>
      }
    >
      {co.phase === 'waiting' && (
        <p className="m-0 rounded-[10px] border border-accent/45 bg-accent/[0.06] px-3 py-2 text-[13px] text-fg" data-brain-cloud-waiting role="status">
          Waiting for the payment in your browser… This updates by itself.{' '}
          {co.payUrl && <a href={co.payUrl} target="_blank" rel="noreferrer" className="text-accent underline" {...extProps('Stripe’s payment page')}>Open the payment page again</a>}
          {' · '}<button type="button" className="text-accent underline" onClick={() => void co.check()}>Check now</button>
        </p>
      )}
      {co.err && <p className="m-0 text-[13px] text-danger" data-brain-cloud-error>{co.err}</p>}
      {co.phase !== 'active' && (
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
      )}
    </UpsellDialog>
  )
}
