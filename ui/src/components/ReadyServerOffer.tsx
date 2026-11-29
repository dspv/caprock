/**
 * The ready server offer, for a Mac that runs out of room (ADR-114, amended
 * 2026-11-29; owner, translated: "when the Mac is heavily loaded, offer to
 * try a server with an interesting banner; a modal shows how it works and
 * sends to payment, recommending a specific server by load").
 *
 * - **The banner** (the edge strip, beside the Mail strip) shows only when
 *   `GET /v1/machines/server-advice` says `suggest`: memory ran short on 3
 *   or more of the last 7 days, no computer is linked here, no ready server
 *   is on its way, Settings → Computers' *Suggest a ready server when this
 *   Mac is overloaded* is on, and caprock.dev says ready servers are on
 *   sale (the daemon's gate, `internal/daemon/serveradvice.go`). It holds the
 *   one offer slot (lib/nudges.ts) and its small line is the measured reason
 *   alone (*Memory ran short on 4 of the last 7 days.*; owner, translated:
 *   "shorten the smallest text"). *Remind me later* is three days of silence
 *   (`ready-server-soon`), *Not now* two weeks (`ready-server-later`); the
 *   daemon keeps both and meanwhile does not even ask caprock.dev.
 * - **See how it works** opens the dialog, short and large (owner,
 *   translated: "the modal must be big, clear and short"): one headline,
 *   three steps of a few words each, the *Monthly | Yearly* switch and the
 *   two sizes with the one this computer's week points to marked, one big
 *   **Continue to payment · $39 a month** (it names the charge, the same
 *   order Get a ready server makes, `useServerOrder`), and *How it works,
 *   and prices compared* opening caprock.dev/servers in the browser. What
 *   Continue sends (rule 4) is one line under a small *What is sent*.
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
import { CloseButton, DialogBackdrop } from './Dialog'
import { useDialogFocus } from './UpsellDialog'
import { FinishPaying, ORDER_SENDS, ServerSizes, continueLabel, firstPick, useOrdersEvent, usePeriod, useServerOrder } from './ReadyServer'

/** The site page that explains a ready server and compares its price. */
export const HOW_IT_WORKS_URL = 'https://caprock.dev/servers/?ref=app'

/** Whether the banner may show, from the daemon's answer and the two dismissals. */
export function offerShown(advice: ServerAdvice | undefined, due: boolean): boolean {
  return Boolean(due && advice?.suggest && advice.suggest_reason)
}

/** What the banner and the dialog call this computer. */
function thisOne(): string {
  return isMacPlatform() ? 'Mac' : 'computer'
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
          line={advice.data?.suggest_reason}
          actions={<>
            <BannerButton onClick={() => setOpen(true)} data-ready-offer-open>See how it works</BannerButton>
            <BannerDismiss onClick={() => markAnswered('ready-server-soon', now)} title="Ask again in three days" data-ready-offer-soon>Remind me later</BannerDismiss>
            <BannerDismiss onClick={() => markAnswered('ready-server-later', now)} title="Hide this for two weeks" data-ready-offer-later>Not now</BannerDismiss>
          </>}
        />
      )}
      {open && <ReadyServerDialog advice={advice.data} onClose={() => setOpen(false)} />}
    </>
  )
}

/** The three steps, a few words each. */
export function offerSteps(here: string): string[] {
  return ['Pay on Stripe', `It sets itself up and joins this ${here}`, `Your agents run there; this ${here} stays light`]
}

function Steps() {
  return (
    <ol className="m-0 grid min-w-0 list-none gap-2.5 p-0" data-ready-offer-steps>
      {offerSteps(thisOne()).map((line, i) => (
        <li key={line} className="flex min-w-0 items-center gap-3 text-[16px] leading-snug text-fg">
          <span aria-hidden className="flex h-7 w-7 flex-none items-center justify-center rounded-full bg-accent text-[14px] font-semibold text-panel">{i + 1}</span>
          <span className="min-w-0">{line}</span>
        </li>
      ))}
    </ol>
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
              {pay ? 'Finish paying on Stripe' : 'Give your agents a server of their own'}
            </h2>
          </div>
          <CloseButton onClick={onClose} className="-mr-2 -mt-1 ml-auto" />
        </header>
        {pay
          ? <div className="px-7 pb-6 pt-4 text-[14px]"><FinishPaying pay={pay} /></div>
          : (
            <>
              <div className="px-7 pt-5"><Steps /></div>
              <div className="grid min-w-0 gap-3 px-7 pt-6">
                {list.error && !list.data && <span role="alert" className="text-[13px] text-danger">Could not read the sizes: {list.error.message}</span>}
                {sizes.length > 0 && <ServerSizes sizes={sizes} advice={advice} pick={pick} onPick={setSize} period={period} onPeriod={setPeriod} yearly={yearly} large />}
                {err && <span role="alert" className="text-[13px] text-danger">{err}</span>}
              </div>
              <div className="grid min-w-0 gap-3 px-7 pb-5 pt-6">
                <button type="button" onClick={() => void order(pick, period)} disabled={busy || !pick} className="w-full rounded-md bg-accent px-4 py-3 text-[16px] font-semibold text-panel disabled:opacity-50" data-ready-offer-order title={extTitle('Stripe’s payment page')}>
                  {busy ? 'Preparing the order…' : continueLabel(picked, period)}
                </button>
                <a href={HOW_IT_WORKS_URL} target="_blank" rel="noreferrer" title={extTitle('caprock.dev')} className="justify-self-center text-[14px] text-accent hover:underline" data-ready-offer-site>
                  How it works, and prices compared
                </a>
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
