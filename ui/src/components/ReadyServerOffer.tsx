/**
 * The ready server offer, for a Mac that runs out of room (ADR-114, amended
 * 2026-11-29; owner, translated: "when the Mac is heavily loaded, offer to
 * try a server with an interesting banner; a modal shows how it works and
 * sends to payment, recommending a specific server by load").
 *
 * - **The banner** (the edge strip, beside the Mail strip) shows only when
 *   `GET /v1/machines/server-advice` says `suggest`: memory ran short on 3
 *   or more of the last 7 days, no ready server of ours is bought or on its
 *   way, and caprock.dev says ready servers are on sale (the daemon's gate,
 *   `internal/daemon/serveradvice.go`). Since 2026-12-07 a linked computer
 *   no longer keeps it away and there is no Settings switch (owner): its
 *   *Remind me later* and *Not now* are how to quiet it. It holds the
 *   one offer slot (lib/nudges.ts). The owner on the first draft
 *   (2026-11-30, translated): "the banner needs some benefit, some powerful
 *   conversion element; 'How it works' should be a noticeable button — not
 *   the main one, but noticeable". So the title is the benefit with the size
 *   this computer's week points to (*Give your agents 48 GB and keep this Mac
 *   fast*), the small line is the measured pain and the price hook (*Memory
 *   ran short on 4 of the last 7 days. From $39 a month, cancel any time.*,
 *   the price from the daemon's sizes, never typed). Three controls (owner,
 *   final, 2026-11-30): **Details and price…** opens the dialog (the
 *   ellipsis says a dialog opens, not a purchase), *Remind me later* is
 *   three days of silence (`ready-server-soon`) and a quiet *Not now* two
 *   weeks (`ready-server-later`); the daemon reads both marks and meanwhile
 *   does not even ask caprock.dev. The site page is opened from the dialog
 *   only.
 * - **The dialog** is short and large (owner, translated: "the modal must be
 *   big, clear and short"): the same benefit as the headline, the measured
 *   reason under it, three lines that answer the doubts (nothing to set up,
 *   runs with the lid closed, cancel any time), the *Monthly | Yearly* switch
 *   and the two sizes with the recommended one marked, one big **Continue to
 *   payment · $59 a month** (it names the charge, the same order Get a ready
 *   server makes, `useServerOrder`) and under it the outlined **How it works
 *   and prices compared**, opening caprock.dev/servers with this computer's
 *   recommendation in the URL fragment (`howItWorksUrl`). What Continue sends (rule 4) is one line under a
 *   small *What is sent*.
 *
 * Never on a paired device (an order is made on the machine itself) and
 * never in the iOS app, which sells nothing (ADR-083).
 */
import { useState } from 'react'
import { isPairedDevice } from '@/lib/api'
import { isMacPlatform } from '@/lib/appmode'
import { orderApi, serverPrice, type ServerAdvice, type ServerSize } from '@/lib/machines'
import { useApi } from '@/lib/useApi'
import { markAnswered, usePromptDue } from '@/lib/prompts'
import { openExternal, useNudgeSlot } from '@/lib/nudges'
import { sellsHere } from '@/native/platform'
import { extTitle } from '@/lib/externalLinks'
import { Banner, BannerButton, BannerDismiss } from './Banner'
import { CloseButton, DialogBackdrop } from './Dialog'
import { useDialogFocus } from './UpsellDialog'
import { FinishPaying, ORDER_SENDS, ServerSizes, continueLabel, firstPick, useOrdersEvent, usePeriod, useServerOrder } from './ReadyServer'

/** The site page that explains a ready server and compares its price. */
export const HOW_IT_WORKS_URL = 'https://caprock.dev/servers/?ref=app'

/**
 * That page with this computer's recommendation in the URL fragment (owner's
 * review, 2026-11-30): `#for=48&agents=8&short=4of7`. A fragment never
 * leaves the browser — it is not in the request caprock.dev receives — so
 * rule 4 holds; the page reads it client-side to mark *Recommended for you*.
 * Only the size id, the peak agents and the short days, each a small whole
 * number; without a recommendation, the bare page.
 */
export function howItWorksUrl(advice: ServerAdvice | undefined): string {
  const size = advice?.recommend
  if (!size || !/^(24|48)$/.test(size)) return HOW_IT_WORKS_URL
  const parts = [`for=${size}`]
  const agents = advice.stats?.peak_agents
  if (typeof agents === 'number' && Number.isInteger(agents) && agents > 0 && agents < 100) parts.push(`agents=${agents}`)
  const short = /^Memory ran short on (\d) of the last (\d) days\.$/.exec(advice.suggest_reason ?? '')
  if (short) parts.push(`short=${short[1]}of${short[2]}`)
  return `${HOW_IT_WORKS_URL}#${parts.join('&')}`
}

/** Whether the banner may show, from the daemon's answer and the two dismissals. */
export function offerShown(advice: ServerAdvice | undefined, due: boolean): boolean {
  return Boolean(due && advice?.suggest && advice.suggest_reason)
}

/** What the banner and the dialog call this computer. */
function thisOne(): string {
  return isMacPlatform() ? 'Mac' : 'computer'
}

/**
 * The benefit, with the size this computer's week points to: "Give your
 * agents 48 GB and keep this Mac fast"; without a recommendation, "a server".
 */
export function offerTitle(advice: ServerAdvice | undefined, here: string, sentences = false): string {
  const gb = advice?.recommend && /^\d+$/.test(advice.recommend) ? `${advice.recommend} GB` : 'a server'
  return sentences ? `Give your agents ${gb}. Keep this ${here} fast.` : `Give your agents ${gb} and keep this ${here} fast`
}

/** "From $39 a month": the cheapest size's monthly charge, as the daemon prices it. */
export function fromPrice(sizes: readonly ServerSize[] | undefined): string {
  const cheapest = [...(sizes ?? [])].sort((a, b) => a.price_usd - b.price_usd)[0]
  return cheapest ? `From ${serverPrice(cheapest, 'month').charge}` : ''
}

export function ReadyServerStrip({ now = Date.now() }: { now?: number }) {
  const here = !isPairedDevice() && sellsHere()
  const later = usePromptDue('ready-server-later', now)
  const soon = usePromptDue('ready-server-soon', now)
  const due = later && soon
  const advice = useApi(() => orderApi.advice(), [], { live: false, intervalMs: 600_000, active: here && due })
  // An order made anywhere on this page: the daemon's gate then says no.
  useOrdersEvent(advice.refresh)
  const [open, setOpen] = useState(false)
  const mine = useNudgeSlot('ready-server', here && offerShown(advice.data, due))
  // The sizes, for the price hook: read only while the banner is up.
  const sizes = useApi(() => orderApi.list(), [], { live: false, active: mine })
  const from = fromPrice(sizes.data?.sizes)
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
          title={offerTitle(advice.data, thisOne())}
          line={<>
            <span data-ready-offer-why>{advice.data?.suggest_reason}</span>
            {from && <> <b className="font-semibold text-fg" data-ready-offer-from>{from}</b>, cancel any time.</>}
          </>}
          actions={<>
            <BannerButton onClick={() => setOpen(true)} data-ready-offer-open>Details and price…</BannerButton>
            <BannerButton kind="ghost" onClick={() => markAnswered('ready-server-soon', now)} title="Ask again in three days" data-ready-offer-soon>Remind me later</BannerButton>
            <BannerDismiss onClick={() => markAnswered('ready-server-later', now)} title="Hide this for two weeks" data-ready-offer-later>Not now</BannerDismiss>
          </>}
        />
      )}
      {open && <ReadyServerDialog advice={advice.data} onClose={() => setOpen(false)} />}
    </>
  )
}

/** The three doubts the dialog answers, a few words each. */
export function offerPoints(here: string): string[] {
  return [
    `Nothing to set up: it installs everything and joins this ${here} by itself`,
    `Your agents keep working with this ${here}’s lid closed`,
    'Cancel any time; it runs to the end of what you paid',
  ]
}

function Points() {
  return (
    <ul className="m-0 grid min-w-0 list-none gap-2 p-0" data-ready-offer-points>
      {offerPoints(thisOne()).map((line) => (
        <li key={line} className="flex min-w-0 items-start gap-2.5 text-[15px] leading-snug text-fg">
          <span aria-hidden className="mt-[1px] flex h-5 w-5 flex-none items-center justify-center rounded-full bg-accent/20 text-[12px] font-bold text-accent">✓</span>
          <span className="min-w-0">{line}</span>
        </li>
      ))}
    </ul>
  )
}

export function ReadyServerDialog({ advice, onClose }: { advice?: ServerAdvice; onClose: () => void }) {
  const panel = useDialogFocus()
  const list = useApi(() => orderApi.list(), [], { live: false })
  const sizes = list.data?.sizes ?? []
  const [size, setSize] = useState('')
  const { period, setPeriod, yearly } = usePeriod(sizes)
  const { busy, err, pay, order } = useServerOrder()
  const pick = size || firstPick(sizes, advice)
  const picked = sizes.find((s) => s.id === pick)
  return (
    <DialogBackdrop
      onClose={onClose}
      className="fixed inset-0 z-30 flex items-start justify-center overflow-y-auto bg-black/55 px-3 py-[6vh] sm:px-4"
      role="dialog"
      aria-modal="true"
      aria-label="A ready server"
    >
      <div
        ref={panel}
        className="w-[600px] max-w-full overflow-hidden rounded-[16px] border border-border-strong bg-panel shadow-[var(--shadow-panel)]"
        onClick={(e) => e.stopPropagation()}
        data-ready-offer
      >
        <header className="flex items-start gap-3 px-7 pt-6">
          <div className="min-w-0">
            <p className="m-0 font-mono text-[12px] uppercase tracking-[0.14em] text-accent">Ready server</p>
            <h2 className="m-0 mt-1.5 text-[28px] font-semibold leading-[1.15] tracking-[-0.02em] text-fg">
              {pay ? 'Finish paying on Stripe' : offerTitle(advice, thisOne(), true)}
            </h2>
            {!pay && advice?.suggest_reason && <p className="m-0 mt-2 text-[15px] text-warn" data-ready-offer-why>{advice.suggest_reason}</p>}
          </div>
          <CloseButton onClick={onClose} className="-mr-2 -mt-1 ml-auto" />
        </header>
        {pay
          ? <div className="px-7 pb-6 pt-4 text-[14px]"><FinishPaying pay={pay} /></div>
          : (
            <>
              <div className="px-7 pt-5"><Points /></div>
              <div className="grid min-w-0 gap-3 px-7 pt-6">
                {list.error && !list.data && <span role="alert" className="text-[13px] text-danger">Could not read the sizes: {list.error.message}</span>}
                {sizes.length > 0 && <ServerSizes sizes={sizes} advice={advice} pick={pick} onPick={setSize} period={period} onPeriod={setPeriod} yearly={yearly} large />}
                {err && <span role="alert" className="text-[13px] text-danger">{err}</span>}
              </div>
              <div className="grid min-w-0 gap-2.5 px-7 pb-6 pt-6">
                <button type="button" onClick={() => void order(pick, period)} disabled={busy || !pick} className="w-full rounded-md bg-accent px-4 py-3 text-[16px] font-semibold text-panel disabled:opacity-50" data-ready-offer-order title={extTitle('Stripe’s payment page')}>
                  {busy ? 'Preparing the order…' : continueLabel(picked, period)}
                </button>
                <button type="button" onClick={() => openExternal(howItWorksUrl(advice))} title={extTitle('caprock.dev')} className="w-full rounded-md border border-accent/60 bg-accent/10 px-4 py-2.5 text-[14.5px] font-semibold text-accent hover:bg-accent/15" data-ready-offer-site>
                  How it works and prices compared ↗
                </button>
              </div>
            </>
          )}
        <details className="border-t border-border px-7 py-3 text-[12px] text-fg-muted" data-ready-offer-sends>
          <summary className="cursor-pointer select-none text-fg-faint hover:text-fg">What is sent</summary>
          <p className="m-0 mt-1.5">{ORDER_SENDS}</p>
        </details>
      </div>
    </DialogBackdrop>
  )
}
