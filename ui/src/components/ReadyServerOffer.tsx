/**
 * The ready server offer, for a Mac that runs out of room (ADR-114, amended
 * 2026-11-29; owner, translated: "when the Mac is heavily loaded, offer to
 * try a server with an interesting banner; a modal shows how it works and
 * sends to payment, recommending a specific server by load").
 *
 * - **The banner** (the edge strip, beside the Mail strip) shows only when
 *   `GET /v1/machines/server-advice` says `suggest`: this computer ran short
 *   of memory repeatedly in the last day, no computer is linked here, no
 *   ready server is on its way, Settings → Computers' *Suggest a ready
 *   server when this Mac is overloaded* is on, and caprock.dev says ready
 *   servers are on sale (the daemon's gate, `internal/daemon/serveradvice.go`).
 *   It holds the one offer slot (lib/nudges.ts) and names the measured
 *   reason. *Not now* is two weeks of silence (`ready-server-later`), kept
 *   on the daemon, which then does not even ask caprock.dev.
 * - **See how it works** opens the dialog: three steps, the *Monthly |
 *   Yearly* switch and the two sizes with the one this computer's week points
 *   to marked, and **Continue to payment · $39 a month** (it names the
 *   charge), the same order Get a ready server makes (`useServerOrder`).
 *
 * Never on a paired device (an order is made on the machine itself) and
 * never in the iOS app, which sells nothing (ADR-083).
 */
import { useState } from 'react'
import { isPairedDevice } from '@/lib/api'
import { isMacPlatform } from '@/lib/appmode'
import { orderApi, type ServerAdvice } from '@/lib/machines'
import { useApi } from '@/lib/useApi'
import { markAnswered, usePromptDue } from '@/lib/prompts'
import { useNudgeSlot } from '@/lib/nudges'
import { sellsHere } from '@/native/platform'
import { extTitle } from '@/lib/externalLinks'
import { Banner, BannerButton, BannerDismiss } from './Banner'
import { UpsellDialog } from './UpsellDialog'
import { FinishPaying, ORDER_SENDS, ServerSizes, continueLabel, firstPick, useOrdersEvent, usePeriod, useServerOrder } from './ReadyServer'

/** Whether the banner may show, from the daemon's answer and Not now's mark. */
export function offerShown(advice: ServerAdvice | undefined, due: boolean): boolean {
  return Boolean(due && advice?.suggest && advice.suggest_reason)
}

/** What the banner and the dialog call this computer. */
function thisOne(): string {
  return isMacPlatform() ? 'Mac' : 'computer'
}

export function ReadyServerStrip({ now = Date.now() }: { now?: number }) {
  const here = !isPairedDevice() && sellsHere()
  const due = usePromptDue('ready-server-later', now)
  const advice = useApi(() => orderApi.advice(), [], { live: false, intervalMs: 600_000, active: here && due })
  // An order made anywhere on this page: the daemon's gate then says no.
  useOrdersEvent(advice.refresh)
  const [open, setOpen] = useState(false)
  const mine = useNudgeSlot('ready-server', here && offerShown(advice.data, due))
  // One place in the tree for the dialog, banner or not, so an order made
  // in it (after which the banner goes) keeps the dialog and its Stripe line.
  return (
    <>
      {mine && (
        <Banner
          id="ready-server"
          edge
          art="server"
          role="region"
          label="A ready server"
          title={`Your agents have outgrown this ${thisOne()}`}
          line={<>{advice.data?.suggest_reason} A ready server runs them while this {thisOne()} stays light, or sleeps.</>}
          actions={<>
            <BannerButton onClick={() => setOpen(true)} data-ready-offer-open>See how it works</BannerButton>
            <BannerDismiss onClick={() => markAnswered('ready-server-later', now)} title="Hide this for two weeks" data-ready-offer-later>Not now</BannerDismiss>
          </>}
        />
      )}
      {open && <ReadyServerDialog advice={advice.data} onClose={() => setOpen(false)} />}
    </>
  )
}

function steps(here: string): [string, string][] {
  return [
    ['Pay', 'Pick a size and pay on Stripe, monthly or yearly.'],
    ['It sets itself up', `The server installs Caprock and joins this ${here} by itself.`],
    ['Your agents run there', `Start and watch them from here or your phone. This ${here} stays light.`],
  ]
}

function Steps() {
  const STEPS = steps(thisOne())
  return (
    <ol className="grid min-w-0 grid-cols-1 gap-2 sm:grid-cols-3" data-ready-offer-steps>
      {STEPS.map(([title, line], i) => (
        <li key={title} className="grid min-w-0 content-start gap-1 rounded-md border border-border bg-panel-2 px-3 py-2.5">
          <span className="flex items-center gap-2">
            <span aria-hidden className="flex h-5 w-5 flex-none items-center justify-center rounded-full bg-accent text-[11px] font-semibold text-panel">{i + 1}</span>
            <b className="text-[13px] font-semibold text-fg">{title}</b>
          </span>
          <span className="text-[12.5px] leading-snug text-fg-muted">{line}</span>
        </li>
      ))}
    </ol>
  )
}

export function ReadyServerDialog({ advice, onClose }: { advice?: ServerAdvice; onClose: () => void }) {
  const list = useApi(() => orderApi.list(), [], { live: false })
  const sizes = list.data?.sizes ?? []
  const [size, setSize] = useState('')
  const { period, setPeriod, yearly } = usePeriod(sizes)
  const { busy, err, pay, order } = useServerOrder()
  const pick = size || firstPick(sizes, advice)
  const picked = sizes.find((s) => s.id === pick)
  return (
    <UpsellDialog
      label="A ready server"
      eyebrow="Ready server"
      title={pay ? 'Finish paying on Stripe' : 'Give your agents a server of their own'}
      onClose={onClose}
      picture={<Steps />}
      actions={pay
        ? <FinishPaying pay={pay} />
        : (
          <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
            <button type="button" onClick={() => void order(pick, period)} disabled={busy || !pick} className="shrink-0 rounded-sm bg-accent px-3 py-1.5 text-[13px] font-medium text-panel disabled:opacity-50" data-ready-offer-order title={extTitle('Stripe’s payment page')}>
              {busy ? 'Preparing the order…' : continueLabel(picked, period)}
            </button>
            <button type="button" onClick={onClose} className="text-[12.5px] text-fg-faint underline hover:text-fg">Close</button>
          </span>
        )}
      footer={<span className="text-fg-muted" data-ready-offer-sends>{ORDER_SENDS}</span>}
    >
      <div className="grid min-w-0 gap-2.5" data-ready-offer>
        {advice?.suggest_reason && <p className="m-0 text-[13px] text-fg" data-ready-offer-why>{advice.suggest_reason}</p>}
        {list.error && !list.data && <span role="alert" className="text-[12.5px] text-danger">Could not read the sizes: {list.error.message}</span>}
        {sizes.length > 0 && <ServerSizes sizes={sizes} advice={advice} pick={pick} onPick={setSize} period={period} onPeriod={setPeriod} yearly={yearly} />}
        {err && <span role="alert" className="text-[12.5px] text-danger">{err}</span>}
      </div>
    </UpsellDialog>
  )
}
