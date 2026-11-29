/**
 * Get a ready server (ADR-114): beside *Add with a key* and *New server* in
 * *Add a computer*. Caprock sells the server; nothing about connecting it is
 * the buyer's job.
 *
 * - **Get a ready server** opens the panel: a *Monthly | Yearly* switch
 *   (Monthly first; Yearly is two months free), the two sizes side by side
 *   with their Stripe prices for that period (from
 *   `GET /v1/machines/server-orders`, which names them: "$39 / month", or
 *   "$390 / year" over "$32.50 a month · 2 months free"), the one this
 *   computer's load points to marked *Recommended for you* with its measured
 *   reason (`GET /v1/machines/server-advice`), what the server gets, and what
 *   this click sends to caprock.dev (rule 4).
 * - **Continue to payment · $390 a year** (it names what will be charged) is
 *   `POST /v1/machines/server-order {size, period}`: the daemon
 *   makes an order id and a key that lives 24 hours, registers the order
 *   with caprock.dev and answers the Stripe payment link, which opens in the
 *   browser. The panel then says the server shows up in Connected computers.
 *
 * `ServerOrderRows` are those rows: one per order on its way (paid, being
 * created, booting, installing Caprock), or one that went wrong; once the
 * server joins it is an ordinary computer row, with *stops on <date>* if its
 * subscription was cancelled (`orderStops`).
 */
import { useEffect, useState } from 'react'
import { errText, ApiError } from '@/lib/api'
import { monthsFree, orderApi, orderLine, ORDERS_EVENT, preparing, serverPrice, stopsOn, type ServerAdvice, type ServerOrder, type ServerPeriod, type ServerSize } from '@/lib/machines'
import { useApi } from '@/lib/useApi'
import { openExternal } from '@/lib/nudges'
import { extTitle } from '@/lib/externalLinks'

/** What a failed order means, for a person. */
export function orderError(e: unknown): string {
  if (!(e instanceof ApiError)) return errText(e)
  const msg = (e.body as { error?: string } | undefined)?.error ?? e.message
  switch (e.status) {
    case 503: return 'Ready servers are not on sale yet. New server → I’ll create it at a provider sets one up on your own account meanwhile.'
    case 409: return msg
    case 502: return `Could not start the order: ${msg}. Try again in a minute.`
  }
  return msg
}

/** "$39 a month", from the Stripe price the daemon names. */
export function priceLine(s: ServerSize): string {
  return serverPrice(s, 'month').charge
}

/** Yearly is offered when the daemon names a yearly price for every size. */
export function yearlyOffered(sizes: readonly ServerSize[]): boolean {
  return sizes.length > 0 && sizes.every((s) => !!s.year_usd)
}

/** *Monthly | Yearly*, above the two sizes; Yearly carries what it saves. */
export function PeriodSwitch({ period, onPeriod, free, large = false }: { period: ServerPeriod; onPeriod: (p: ServerPeriod) => void; free: number; large?: boolean }) {
  return (
    <div role="radiogroup" aria-label="Billing period" className={`inline-flex w-fit min-w-0 max-w-full rounded-md border border-border bg-panel p-0.5 ${large ? 'text-[14px]' : 'text-[12.5px]'}`} data-ready-server-period>
      {(['month', 'year'] as const).map((p) => (
        <button
          key={p}
          type="button"
          role="radio"
          aria-checked={period === p}
          onClick={() => onPeriod(p)}
          data-ready-server-period-option={p}
          className={`flex min-w-0 items-center gap-1.5 whitespace-nowrap rounded-[5px] ${large ? 'px-4 py-1.5' : 'px-3 py-1'} ${period === p ? 'bg-accent/15 font-medium text-fg' : 'text-fg-muted hover:text-fg'}`}
        >
          {p === 'month' ? 'Monthly' : 'Yearly'}
          {p === 'year' && free > 0 && (
            <span className="rounded-full bg-accent/20 px-1.5 py-[1px] text-[10.5px] font-semibold text-accent" data-ready-server-free>{free} months free</span>
          )}
        </button>
      ))}
    </div>
  )
}

/** A size's price on its card: the headline, and for a year what it comes to a month. */
export function SizePrice({ s, period, large = false }: { s: ServerSize; period: ServerPeriod; large?: boolean }) {
  const p = serverPrice(s, period)
  return (
    <span className="grid min-w-0" data-ready-server-price>
      <span className={`num font-semibold text-fg ${large ? 'text-[24px] leading-tight tracking-[-0.01em]' : 'text-[14px]'}`}>{p.price}</span>
      {p.under && <span className={`num text-fg-muted ${large ? 'text-[13px]' : 'text-[12px]'}`}>{p.under}</span>}
    </span>
  )
}

/** "Continue to payment · $390 a year": the button names what will be charged. */
export function continueLabel(s: ServerSize | undefined, period: ServerPeriod): string {
  return s ? `Continue to payment · ${serverPrice(s, period).charge}` : 'Continue to payment'
}

/**
 * The period picked: Monthly first, Yearly only while every size has a yearly
 * price. `period` is what an order is made for.
 */
export function usePeriod(sizes: readonly ServerSize[]) {
  const [chosen, setPeriod] = useState<ServerPeriod>('month')
  const yearly = yearlyOffered(sizes)
  const period: ServerPeriod = yearly ? chosen : 'month'
  return { period, setPeriod, yearly }
}

/**
 * The period switch above the two sizes side by side (owner, 2026-11-29: "a
 * choice of two, one cheaper and the one we recommend"): the one this
 * computer's own load points to is marked *Recommended for you* with the
 * measured reason under the pair; with too little history, no mark and the
 * line that says why. The other size is always one click, and switching the
 * period keeps the size picked.
 */
export function ServerSizes({ sizes, advice, pick, onPick, period, onPeriod, yearly, large = false }: {
  sizes: ServerSize[]
  advice?: ServerAdvice
  pick: string
  onPick: (id: string) => void
  period: ServerPeriod
  onPeriod: (p: ServerPeriod) => void
  yearly: boolean
  /** The short offer dialog: bigger type, and no reason line under the sizes. */
  large?: boolean
}) {
  const reco = advice?.recommend
  return (
    <div className={`grid min-w-0 ${large ? 'gap-3' : 'gap-2'}`}>
      {yearly && <PeriodSwitch period={period} onPeriod={onPeriod} free={monthsFree(sizes)} large={large} />}
      <div role="radiogroup" aria-label="Server size" className="grid min-w-0 grid-cols-1 gap-2 sm:grid-cols-2" data-ready-server-sizes>
        {sizes.map((s) => (
          <button
            key={s.id}
            type="button"
            role="radio"
            aria-checked={pick === s.id}
            onClick={() => onPick(s.id)}
            data-ready-server-size={s.id}
            data-recommended={reco === s.id || undefined}
            className={`grid min-w-0 rounded-md border text-left ${large ? 'gap-1 border-2 px-4 py-3' : 'gap-0.5 px-3 py-2'} ${pick === s.id ? 'border-accent bg-accent/10' : 'border-border hover:border-border-strong'}`}
          >
            <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
              <b className={`font-semibold text-fg ${large ? 'text-[15px]' : ''}`}>{s.memory} of memory</b>
              {reco === s.id && <span className="rounded-full bg-accent px-1.5 py-[1px] text-[10.5px] font-semibold uppercase tracking-[0.06em] text-panel" data-ready-server-reco>Recommended for you</span>}
            </span>
            <SizePrice s={s} period={period} large={large} />
          </button>
        ))}
      </div>
      {advice && !large && (reco && advice.reason
        ? <span className="text-[12.5px] text-fg" data-ready-server-reason>{advice.reason}</span>
        : advice.no_advice ? <span className="text-[12px] text-fg-faint" data-ready-server-no-advice>{advice.no_advice}</span> : null)}
    </div>
  )
}

/** The size picked first: the recommended one, else the cheaper. */
export function firstPick(sizes: readonly ServerSize[], advice?: ServerAdvice): string {
  const reco = advice?.recommend
  return reco && sizes.some((s) => s.id === reco) ? reco : sizes[0]?.id ?? ''
}

/** Making an order: Stripe's page opened in the browser, or why not. */
export function useServerOrder(onOrdered?: () => void) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [pay, setPay] = useState('')
  const order = async (size: string, period: ServerPeriod) => {
    if (!size) return
    setBusy(true)
    setErr('')
    try {
      const made = await orderApi.order(size, period)
      setPay(made.pay_url)
      openExternal(made.pay_url)
      window.dispatchEvent(new Event(ORDERS_EVENT))
      onOrdered?.()
    } catch (e) {
      setErr(orderError(e))
    } finally {
      setBusy(false)
    }
  }
  const reset = () => { setPay(''); setErr('') }
  return { busy, err, pay, order, reset }
}

/** After the order: finish on Stripe, and what happens next. */
export function FinishPaying({ pay }: { pay: string }) {
  return (
    <span className="text-[12.5px] text-fg-muted">
      The payment page opened in your browser{' '}
      (<a href={pay} target="_blank" rel="noreferrer" title={extTitle('Stripe’s payment page for this order')} className="text-accent hover:underline" data-ready-server-pay>open it again</a>).
      Once you have paid, the server appears under Connected computers, is created, installs Caprock and joins this computer by itself.
      Your Mac or PC can sleep meanwhile: the server keeps trying to join for 24 hours.
    </span>
  )
}

/** Rule 4: what Continue sends, said before it is pressed. */
export const ORDER_SENDS = 'Continue sends caprock.dev the size, monthly or yearly, an order number and the server’s setup script with a one-time key inside; caprock.dev keeps the script encrypted until your server is created and deletes it then. Your sessions and files never go there. Whoever runs the server — us, and the hosting company, as with any server — can read what is on it.'

export function ReadyServer({ sizes, onOrdered }: { sizes: ServerSize[]; onOrdered: () => void }) {
  const [open, setOpen] = useState(false)
  const [size, setSize] = useState('')
  const { period, setPeriod, yearly } = usePeriod(sizes)
  const { busy, err, pay, order, reset } = useServerOrder(onOrdered)
  // Read when the panel opens: this computer's own week, measured here.
  const advice = useApi(() => orderApi.advice(), [open], { live: false, active: open })
  const pick = size || firstPick(sizes, advice.data)
  const picked = sizes.find((s) => s.id === pick)
  const close = () => { setOpen(false); reset() }

  if (!open) {
    return (
      <div className="grid min-w-0 gap-1.5" data-ready-server="closed">
        <span className="flex min-w-0 flex-wrap items-center gap-2">
          <button type="button" onClick={() => setOpen(true)} className="shrink-0 rounded-sm border border-border-strong px-3 py-1.5 text-[13px] font-medium text-fg hover:border-accent" data-ready-server-open>
            Get a ready server
          </button>
          <span className="text-[12.5px] text-fg-muted">A server from Caprock, set up and linked here by itself: you only pay.</span>
        </span>
      </div>
    )
  }

  if (pay) {
    return (
      <div className="grid min-w-0 gap-2 rounded-md border border-border bg-panel-2 px-3 py-2.5" data-ready-server="paying">
        <span className="text-[13px] font-medium text-fg">Finish paying on Stripe</span>
        <FinishPaying pay={pay} />
        <span><button type="button" onClick={close} className="text-[12.5px] text-fg-faint underline hover:text-fg">Close</button></span>
      </div>
    )
  }

  return (
    <div className="grid min-w-0 gap-2.5 rounded-md border border-border bg-panel-2 px-3 py-2.5" data-ready-server="pick">
      <span className="text-[13px] font-medium text-fg">Get a ready server</span>
      <ServerSizes sizes={sizes} advice={advice.data} pick={pick} onPick={setSize} period={period} onPeriod={setPeriod} yearly={yearly} />
      <span className="text-[12.5px] text-fg-muted">
        An Ubuntu server in the EU, billed {period === 'year' ? 'once a year' : 'monthly'}. It is set up the way New server sets one up — Git, Node.js, Claude Code, Codex, a headless Chromium,
        Caprock at this computer&apos;s version, a firewall that admits nothing inbound and no SSH login — and joins this computer by itself. Then you sign in to your agents there from here.
      </span>
      <span className="text-[12px] text-fg-muted" data-ready-server-sends>{ORDER_SENDS}</span>
      {err && <span role="alert" className="text-[12.5px] text-danger">{err}</span>}
      <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
        <button type="button" onClick={() => void order(pick, period)} disabled={busy || !pick} className="shrink-0 rounded-sm bg-accent px-3 py-1.5 text-[13px] font-medium text-panel disabled:opacity-50" data-ready-server-order {...{ title: extTitle('Stripe’s payment page') }}>
          {busy ? 'Preparing the order…' : continueLabel(picked, period)}
        </button>
        <button type="button" onClick={close} className="text-[12.5px] text-fg-faint underline hover:text-fg">Close</button>
      </span>
    </div>
  )
}

/** The stop date of the server that joined as `machine`, if its subscription was cancelled. */
export function orderStops(orders: readonly ServerOrder[] | undefined, machine: string): number | undefined {
  return orders?.find((o) => o.machine === machine && o.status === 'joined')?.stops_at || undefined
}

/** The orders that get a row of their own: every one but those joined (they are computer rows) and expired ones. */
export function orderRows(orders: readonly ServerOrder[] | undefined): ServerOrder[] {
  return (orders ?? []).filter((o) => o.status !== 'joined' && o.status !== 'expired')
}

export function ServerOrderRows({ orders, onChanged }: { orders: readonly ServerOrder[]; onChanged: () => void }) {
  return <>{orderRows(orders).map((o) => <OrderRow key={o.id} o={o} onChanged={onChanged} />)}</>
}

function OrderRow({ o, onChanged }: { o: ServerOrder; onChanged: () => void }) {
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const going = preparing(o)
  const unpaid = o.status === 'waiting_payment' || o.status === 'unknown'
  const drop = async () => {
    setBusy(true)
    try { await orderApi.drop(o.id); onChanged() } catch (e) { setErr(errText(e)) } finally { setBusy(false) }
  }
  const dot = going ? 'bg-warn' : o.status === 'stopped' ? 'bg-fg-faint' : 'bg-danger'
  return (
    <li data-server-order={o.id} data-status={o.status} className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5 rounded-md border border-border px-3 py-2">
      <span className="grid min-w-0 flex-1 basis-56 gap-0.5">
        <span className="flex min-w-0 items-center gap-1.5">
          <span aria-hidden className={`inline-block h-[7px] w-[7px] shrink-0 rounded-full ${dot} ${going ? 'animate-pulse' : ''}`} />
          <span className="font-medium text-fg">{going ? 'Your server is being prepared' : 'Your ready server'}</span>
          <span className="text-[12px] text-fg-muted">· {o.size} GB · {o.period === 'year' ? 'yearly' : 'monthly'}</span>
        </span>
        <span role="status" className="text-[12.5px] text-fg-muted" data-server-order-line>{orderLine(o)}</span>
        {o.stops_at ? <span className="text-[12px] text-warn" data-server-order-stops>Stops on {stopsOn(o.stops_at)}.</span> : null}
        {o.read_error && <span className="text-[12px] text-fg-faint">caprock.dev did not answer just now; this is what it said last.</span>}
        {err && <span role="alert" className="text-[12px] text-danger">{err}</span>}
      </span>
      {unpaid && o.pay_url && (
        <a href={o.pay_url} target="_blank" rel="noreferrer" title={extTitle('Stripe’s payment page for this order')} className="shrink-0 text-[12px] text-accent hover:underline" data-server-order-pay>Pay</a>
      )}
      {(unpaid || !going) && (
        <button type="button" onClick={() => void drop()} disabled={busy} className="shrink-0 rounded-sm border border-border px-2 py-1 text-[12px] text-fg-muted disabled:opacity-50" data-server-order-drop>
          {unpaid ? 'Cancel' : 'Dismiss'}
        </button>
      )}
    </li>
  )
}

/** Re-reads `refresh` whenever an order is made or dropped on this page. */
export function useOrdersEvent(refresh: () => void) {
  useEffect(() => {
    window.addEventListener(ORDERS_EVENT, refresh)
    return () => window.removeEventListener(ORDERS_EVENT, refresh)
  }, [refresh])
}
