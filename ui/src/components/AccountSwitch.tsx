/**
 * The session's subscription in the inspector, and the two ways to carry
 * the work on on another one (lib/accountSwitch.ts; owner, 2026-12-01).
 *
 * - `HeroAccount`, after the session's title: "· Dspv ▾", muted, never cut
 *   (the title ellipsizes first). With another sign-in to go to, a button
 *   whose menu lists the agent's sign-ins, the current one ticked.
 * - `useAccountRelay`, for Plan limits' rows: which rows offer *Continue
 *   here →*, and the dialog a click opens.
 *
 * Both open the relay dialog (ADR-032): a new session on the picked
 * account, with a summary of this one to read and edit first.
 */
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent as ReactKeyboardEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { isPairedDevice, type SessionSummary, type Subscription } from '@/lib/api'
import { choiceNote, headerAccount, offersContinue } from '@/lib/accountSwitch'
import type { PlanRow } from '@/lib/planRows'
import { hasSubscriptions } from '@/lib/subscriptions'
import { RelayDialog } from './RelayDialog'
import { useSubscriptionList } from './SubscriptionPicker'
import type { SpawnAgent } from './AgentPicker'

type Who = Pick<SessionSummary, 'agent' | 'subscription' | 'cwd'>

/** This view may start a session for `s`: the computer itself, and a folder to start in. */
function canStart(s: Who): boolean {
  return !!s.cwd && !isPairedDevice()
}

const MENU_W = 220

export function HeroAccount({ s, sessionId }: { s: Who; sessionId: string }) {
  const agent = s.agent || 'claude'
  // Asked only when there is something to name, as SubscriptionTag does.
  const wanted = !!s.subscription || hasSubscriptions(agent)
  const { all, loaded } = useSubscriptionList(wanted)
  const [open, setOpen] = useState(false)
  const [target, setTarget] = useState<Subscription | null>(null)
  const [place, setPlace] = useState<CSSProperties | null>(null)
  const button = useRef<HTMLButtonElement>(null)
  const menu = useRef<HTMLDivElement>(null)
  const close = useCallback((refocus: boolean) => {
    setOpen(false)
    if (refocus) button.current?.focus()
  }, [])

  // The menu is drawn on the page's top layer, kept inside the inspector:
  // under the button, moved left as far as it must to fit.
  useLayoutEffect(() => {
    if (!open) return
    const b = button.current?.getBoundingClientRect()
    if (!b) return
    const box = button.current?.closest('aside')?.getBoundingClientRect() ?? { left: 0, right: window.innerWidth }
    const width = Math.min(MENU_W, Math.max(0, box.right - box.left - 16))
    const left = Math.max(box.left + 8, Math.min(b.left, box.right - 8 - width))
    setPlace({ position: 'fixed', top: b.bottom + 4, left, width })
  }, [open])
  // Into the menu once it is placed (a hidden one cannot take the focus).
  useEffect(() => {
    if (open && place) menu.current?.querySelector<HTMLElement>('[role^="menuitem"]:not([aria-checked="true"])')?.focus()
  }, [open, place])
  useEffect(() => {
    if (!open) { setPlace(null); return }
    const away = (e: MouseEvent) => {
      const t = e.target as Node
      if (!menu.current?.contains(t) && !button.current?.contains(t)) close(false)
    }
    const gone = () => close(false)
    document.addEventListener('mousedown', away)
    window.addEventListener('resize', gone)
    // The inspector scrolls under a menu fixed to the page: it goes.
    document.addEventListener('scroll', gone, true)
    return () => {
      document.removeEventListener('mousedown', away)
      window.removeEventListener('resize', gone)
      document.removeEventListener('scroll', gone, true)
    }
  }, [open, close])

  if (!wanted || !loaded) return null
  const acct = headerAccount(all, agent, s.subscription, canStart(s))
  if (!acct) return null
  const name = <><span aria-hidden className="text-fg-faint">·</span> {acct.label}</>
  if (!acct.menu) {
    return <span data-hero-account className="shrink-0 whitespace-nowrap text-[12px] leading-[20px] text-fg-muted" title={acct.title}>{name}</span>
  }

  const onKey = (e: ReactKeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(true); return }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const items = [...(menu.current?.querySelectorAll<HTMLElement>('[role^="menuitem"]') ?? [])]
    const at = items.indexOf(document.activeElement as HTMLElement)
    const next = items[(at + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length]
    next?.focus()
  }

  return (
    <>
      <button
        ref={button}
        type="button"
        data-hero-account
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={`On ${acct.label}. Continue on another account`}
        title={`${acct.title}. Continue on another account: a new session with a summary of this one, which you read first`}
        onClick={() => setOpen((o) => !o)}
        onKeyDown={(e) => { if (e.key === 'Escape' && open) { e.preventDefault(); e.stopPropagation(); close(true) } }}
        className="inline-flex shrink-0 items-baseline gap-1 whitespace-nowrap rounded-[5px] px-1 text-[12px] leading-[20px] text-fg-muted outline-none hover:bg-[var(--app-row-hover)] hover:text-fg focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] aria-expanded:bg-[var(--app-row-hover)] aria-expanded:text-fg"
      >
        {name}<span aria-hidden className="text-[9px] text-fg-faint">▾</span>
      </button>
      {open && createPortal(
        <div ref={menu} role="menu" aria-label="Continue on another account" data-account-menu onKeyDown={onKey} style={place ?? { position: 'fixed', visibility: 'hidden' }}
          className="z-30 grid rounded-[8px] border border-border-strong bg-panel p-1 text-[12.5px] shadow-lg">
          <p className="px-2 pb-0.5 pt-1 text-[11px] text-fg-faint">Continue this work on</p>
          {acct.choices.map((c) => {
            const here = c.id === acct.current
            const note = here ? 'now' : choiceNote(c)
            return (
              <button
                key={c.id}
                type="button"
                role="menuitemradio"
                aria-checked={here}
                onClick={() => {
                  if (here) { close(true); return }
                  setTarget(c)
                  close(false)
                }}
                className={`flex min-w-0 items-center gap-2.5 rounded-[5px] px-2 py-1 text-left outline-none hover:bg-[var(--app-row-hover)] focus-visible:bg-[var(--app-row-hover)] focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] ${here ? 'text-fg-muted' : 'text-fg'}`}
              >
                <span className="min-w-0 flex-1 truncate" title={c.account || undefined}>{c.label}</span>
                {note && <span className="shrink-0 whitespace-nowrap text-[11px] text-fg-faint">{note}</span>}
                {here && <span aria-hidden className="shrink-0 text-[11px] text-ok">✓</span>}
              </button>
            )
          })}
        </div>,
        document.body,
      )}
      {target && <RelayDialog sessionID={sessionId} agent={agent as SpawnAgent} subscription={target} onClose={() => setTarget(null)} />}
    </>
  )
}

/**
 * Plan limits' *Continue here →*: which rows offer it, a click's start, and
 * the dialog it opens (drawn wherever the caller puts `dialog`).
 */
export function useAccountRelay(sessionId: string, s: Who, all: readonly Subscription[]): { offers: (r: PlanRow) => boolean; start: (r: PlanRow) => void; dialog: ReactNode } {
  const [target, setTarget] = useState<Subscription | null>(null)
  const can = canStart(s)
  const offers = (r: PlanRow) => offersContinue(r, s.agent, can) && all.some((x) => x.agent === r.agent && x.id === r.id)
  const start = (r: PlanRow) => {
    const sub = all.find((x) => x.agent === r.agent && x.id === r.id)
    if (sub) setTarget(sub)
  }
  const dialog = target
    ? <RelayDialog sessionID={sessionId} agent={(s.agent || 'claude') as SpawnAgent} subscription={target} onClose={() => setTarget(null)} />
    : null
  return { offers, start, dialog }
}
