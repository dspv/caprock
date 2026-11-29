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
 * - **The banner** (the edge strip, beside the Mail strip) shows when
 *   `brainCloudShown` says so: 2nd Brain holds at least
 *   `BRAIN_CLOUD_MIN_MEMORIES` memories, the cloud copy is neither on nor
 *   waiting for *I saved it*, and neither answer below is still running. It
 *   holds the one offer slot (lib/nudges.ts), never on a paired device and
 *   never in the iOS app, which sells nothing (ADR-083).
 * - **Remind me later** is two weeks of silence (`brain-cloud-later`),
 *   **Not now** two months (`brain-cloud-no`); both kept on the daemon.
 * - **See how it works** opens the dialog: three lines (history, a new
 *   computer, sync), the *Monthly | Yearly* switch, the price, *Subscribe*
 *   and *Learn more*, which opens caprock.dev/brain-cloud/ in the browser.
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

/** The landing page *Learn more* opens. */
export const BRAIN_CLOUD_PAGE = 'https://caprock.dev/brain-cloud/'

/**
 * DRAFT: how much memory makes the offer worth making. A brain of a few dozen
 * memories loses little with the disk; a few hundred are weeks of decisions.
 * A proposal, not a measurement: the owner's brain held 6,373 nodes after
 * 45 days (measured 2026-11-29), so 300 is reached in the first days of
 * real use.
 */
export const BRAIN_CLOUD_MIN_MEMORIES = 300

/** Whether the banner may show, from 2nd Brain's count, the backup's state and the two answers. */
export function brainCloudShown(memories: number | undefined, backup: BrainBackupStatus | undefined, due: boolean): boolean {
  if (!due || memories === undefined || !backup) return false
  if (backup.on || backup.pending) return false
  return memories >= BRAIN_CLOUD_MIN_MEMORIES
}

/** What the banner and the dialog call this computer. */
function thisOne(): string {
  return isMacPlatform() ? 'Mac' : 'computer'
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
          title="Your 2nd Brain lives on one disk"
          line={<><Fig>{n.toLocaleString('en-US')}</Fig> memories, only on this {thisOne()}. Keep 30 days of encrypted copies in the cloud.</>}
          actions={<>
            <BannerButton onClick={() => setOpen(true)} data-brain-cloud-open>See how it works</BannerButton>
            <BannerButton kind="ghost" onClick={() => markAnswered('brain-cloud-later', now)} title="Ask again in two weeks" data-brain-cloud-later>Remind me later</BannerButton>
            <BannerDismiss onClick={() => markAnswered('brain-cloud-no', now)} title="Hide this for two months" data-brain-cloud-no>Not now</BannerDismiss>
          </>}
        />
      )}
      {open && <BrainCloudDialog onClose={() => setOpen(false)} />}
    </>
  )
}

const stroke = { fill: 'none', stroke: 'currentColor', strokeWidth: 1.8, strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const }

const ICONS = {
  back: <svg width="18" height="18" viewBox="0 0 16 16"><path d="M3 3v3.5h3.5" {...stroke} /><path d="M3.4 6.4A5.5 5.5 0 1 1 2.7 9" {...stroke} /><path d="M8 5v3l2 1.5" {...stroke} /></svg>,
  laptop: <svg width="18" height="18" viewBox="0 0 16 16"><rect x="3" y="3.5" width="10" height="7" rx="1.2" {...stroke} /><path d="M1.5 12.5h13" {...stroke} /></svg>,
  sync: <svg width="18" height="18" viewBox="0 0 16 16"><path d="M3 8a5 5 0 0 1 8.5-3.5L13 6M13 2.5V6H9.5M13 8a5 5 0 0 1-8.5 3.5L3 10M3 13.5V10h3.5" {...stroke} /></svg>,
}

function lines(here: string): { icon: keyof typeof ICONS; title: string; line: string }[] {
  return [
    { icon: 'back', title: 'Roll back to any day', line: 'An agent wrecked your memories? Pick a day in the last 30 and they are back.' },
    { icon: 'laptop', title: 'A new computer, all of it back', line: 'A new computer gets its whole 2nd Brain back with the recovery key.' },
    { icon: 'sync', title: 'One brain on every computer', line: `In sync through the cloud, even when this ${here} is off.` },
  ]
}

function Lines() {
  return (
    <ul className="m-0 grid list-none gap-3 p-0" data-brain-cloud-lines>
      {lines(thisOne()).map((l) => (
        <li key={l.title} className="flex items-start gap-3">
          <span aria-hidden className="mt-[1px] inline-flex h-9 w-9 flex-none items-center justify-center rounded-[10px] bg-accent/12 text-accent">{ICONS[l.icon]}</span>
          <span className="min-w-0">
            <b className="block text-[15px] font-semibold leading-snug text-fg">{l.title}</b>
            <span className="block text-[13px] leading-snug text-fg-muted">{l.line}</span>
          </span>
        </li>
      ))}
    </ul>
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

export function BrainCloudDialog({ onClose }: { onClose: () => void }) {
  const [period, setPeriod] = useState<Period>('year')
  const perMonth = BRAIN_CLOUD_PRICE.year / 12
  return (
    <UpsellDialog
      label="2nd Brain Cloud"
      eyebrow="2nd Brain Cloud"
      title="Never lose what your agents learned"
      big
      onClose={onClose}
      picture={<Lines />}
      actions={(
        <span className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-2">
          {/* DRAFT: no payment is wired; the owner approves the offer first. */}
          <button type="button" onClick={() => {}} className="shrink-0 rounded-[8px] bg-accent px-4 py-2 text-[14px] font-semibold text-panel" data-brain-cloud-subscribe>
            {subscribeLabel(period)}
          </button>
          <button type="button" onClick={() => openExternal(BRAIN_CLOUD_PAGE)} className="text-[13px] text-accent hover:underline" data-brain-cloud-more {...extProps('caprock.dev/brain-cloud')}>
            Learn more
          </button>
          <button type="button" onClick={onClose} className="ml-auto text-[12.5px] text-fg-faint underline hover:text-fg">Close</button>
        </span>
      )}
      footer={<span className="text-fg-muted" data-brain-cloud-sends>End-to-end encrypted. Your key never leaves this {thisOne()}; caprock.dev keeps only ciphertext, its size and time.</span>}
    >
      <div className="flex flex-wrap items-end justify-between gap-3 rounded-[12px] border border-border bg-panel-2 px-4 py-3" data-brain-cloud-price>
        <div className="min-w-0">
          <p className="m-0 flex items-baseline gap-1.5">
            <span className="text-[34px] font-semibold leading-none tracking-[-0.03em] text-fg">${period === 'year' ? BRAIN_CLOUD_PRICE.year : BRAIN_CLOUD_PRICE.month}</span>
            <span className="text-[14px] text-fg-muted">{period === 'year' ? 'a year' : 'a month'}</span>
          </p>
          <p className="m-0 mt-1.5 text-[12.5px] text-fg-muted">
            {period === 'year' ? `$${perMonth} a month, billed yearly. Cancel any time.` : 'Billed monthly. Cancel any time.'}
          </p>
        </div>
        <PeriodSwitch period={period} onPeriod={setPeriod} />
      </div>
    </UpsellDialog>
  )
}
