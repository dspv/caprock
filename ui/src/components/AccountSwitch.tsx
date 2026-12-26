/**
 * The session's subscription in the inspector, and the ways to go on on
 * another one (lib/accountSwitch.ts; owner, 2026-12-01).
 *
 * - `HeroAccount`, after the session's title: "· Dspv ▾", muted, never cut
 *   (the title ellipsizes first). With somewhere to go, a button whose menu
 *   lists the other sign-ins, the Codex relays and the current one ticked.
 * - `useAccountMove`, held by the cockpit: what a pick does. Another Claude
 *   Code sign-in is a **move** of the same conversation (ADR-090's
 *   continue-on), asked first in one line (`MoveConfirm`) under the place it
 *   was picked from; Codex is a **relay** from a summary, in its dialog
 *   (ADR-032). A move waits while the session is in a turn.
 */
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { api, errText, isPairedDevice, type SessionSummary, type Subscription } from '@/lib/api'
import { AFTER_TURN, choiceNote, goKind, headerAccount, moveCostLine, moveQuestion, moveStops, offersContinue, type Choice } from '@/lib/accountSwitch'
import { announceContinued } from '@/lib/continueOn'
import { backgroundCounts } from '@/lib/cockpit'
import type { PlanRow } from '@/lib/planRows'
import { hasSubscriptions } from '@/lib/subscriptions'
import { useMachines } from '@/lib/machines'
import { movable, moveLabel, moveMachines, openMove } from '@/lib/moveSession'
import { RelayDialog } from './RelayDialog'
import { useSubscriptionList } from './SubscriptionPicker'
import { SubDot, useSubColorsOf } from './SubColor'
import { subColorOf } from '@/lib/subcolor'
import type { SpawnAgent } from './AgentPicker'
import { AgentGlyph } from './AgentMarks'
import { ChevronIcon, ForwardIcon } from './AppIcons'
import { useAnchoredMenu } from '@/lib/useAnchoredMenu'

type Who = Pick<SessionSummary, 'agent' | 'kind' | 'subscription' | 'cwd' | 'owned' | 'status' | 'activity' | 'background_work' | 'context'>

/** This view may start a session for `s`: the computer itself, and a folder to start in. */
function canStart(s: Who): boolean {
  return !!s.cwd && !isPairedDevice()
}

/** Where a move was asked from: the header's menu, or a Plan limits row (its key). */
export type MoveFrom = 'header' | string

export interface AccountMove {
  /** The session is in a turn: moves wait, *after this turn*. */
  busy: boolean
  /** A pick: a move asks first, a relay opens its dialog. */
  choose: (sub: Subscription, from: MoveFrom) => void
  /** Where the open question is, if any. */
  asking?: MoveFrom
  /** The one-line question, to draw where `asking` says. */
  confirm: ReactNode
  /** The relay's dialog (portalled), drawn anywhere. */
  dialog: ReactNode
  /** Plan limits: which rows offer Continue here, and its pick. */
  offers: (r: PlanRow) => boolean
  startRow: (r: PlanRow) => void
  /** The header menu's last item: this session on another computer (ADR-137), when it can go to one. */
  computer?: { label: string; open: () => void }
}

export function useAccountMove(sessionId: string, s: Who, all: readonly Subscription[], busy: boolean): AccountMove {
  const [ask, setAsk] = useState<{ sub: Subscription; from: MoveFrom } | null>(null)
  const [relayTo, setRelayTo] = useState<Subscription | null>(null)
  const choose = (sub: Subscription, from: MoveFrom) => {
    if (goKind(s.agent, sub) === 'move') setAsk({ sub, from })
    else setRelayTo(sub)
  }
  const can = canStart(s)
  const machines = useMachines().data
  const toComputer = movable(s) ? moveLabel(moveMachines(machines), '') : ''
  const find = (r: PlanRow) => all.find((x) => x.agent === r.agent && x.id === r.id)
  return {
    busy,
    choose,
    asking: ask?.from,
    confirm: ask ? <MoveConfirm key={`${ask.from}|${ask.sub.id}`} sessionId={sessionId} s={s} sub={ask.sub} busy={busy} onDone={() => setAsk(null)} /> : null,
    dialog: relayTo ? <RelayDialog sessionID={sessionId} agent={(relayTo.agent || 'claude') as SpawnAgent} subscription={relayTo} onClose={() => setRelayTo(null)} /> : null,
    offers: (r) => offersContinue(r, s.agent, can) && !!find(r),
    computer: toComputer ? { label: toComputer, open: () => openMove({ session: sessionId, from: '', title: '' }) } : undefined,
    startRow: (r) => { const sub = find(r); if (sub) choose(sub, r.key) },
  }
}

/**
 * "Move this conversation to Zen? It continues there with its full
 * history; this session ends. Confirm · Cancel". Confirm calls continue-on
 * with the target; the tab follows the new session and a toast says where
 * it went (lib/continueOn announceContinued). For a session Caprock did not
 * start the daemon copies it all the same and leaves the original running
 * (`left_running`), so the question says it stays open. When the move ends
 * a process with background work, a warn line under the question names what
 * stops with it: "Its background work stops: 2 subagents, 1 monitor." Under
 * that, muted, what the first reply there costs uncached (`moveCostLine`),
 * when the context and its price are known. A refusal (400 with
 * the daemon's reason) is shown here.
 */
export function MoveConfirm({ sessionId, s, sub, busy, onDone }: { sessionId: string; s: Who; sub: Subscription; busy: boolean; onDone: () => void }) {
  const [sending, setSending] = useState(false)
  const [error, setError] = useState('')
  const confirm = useRef<HTMLButtonElement>(null)
  useEffect(() => { confirm.current?.focus() }, [])
  const go = async () => {
    setSending(true)
    setError('')
    try {
      announceContinued(await api.continueOn(sessionId, sub.id))
      onDone()
    } catch (e) {
      setError(errText(e))
      setSending(false)
    }
  }
  const question = moveQuestion(sub.label, s.owned, s.status === 'ended')
  // Ending the process ends what it runs in the background: said, in its own line (lib/accountSwitch moveStops).
  const stops = moveStops(backgroundCounts(s), s.owned, s.status === 'ended')
  // What the first reply there costs, uncached: a labelled estimate, or no line.
  const cost = moveCostLine(s.context)
  return (
    <div role="group" aria-label={`Move this conversation to ${sub.label}`} data-move-confirm
      onKeyDown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); onDone() } }}
      className="col-span-full grid min-w-0 gap-1.5 rounded-[6px] border border-[var(--app-hairline)] bg-panel-2 px-2 py-1.5 text-[12px] leading-snug">
      <p className="min-w-0 break-words text-fg">{question}</p>
      {stops && <p data-move-stops className="min-w-0 break-words text-[11.5px] text-warn">{stops}</p>}
      {cost && <p data-move-cost className="min-w-0 break-words text-[11.5px] text-fg-muted">{cost}</p>}
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <button ref={confirm} type="button" onClick={() => void go()} disabled={sending || busy} data-move-go
          className="rounded-[5px] border border-accent bg-accent/15 px-2 text-[12px] leading-[20px] text-accent outline-none hover:bg-accent/25 focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] disabled:opacity-50">
          {sending ? 'Moving…' : 'Confirm'}
        </button>
        <button type="button" onClick={onDone}
          className="rounded-[5px] px-1.5 text-[12px] leading-[20px] text-fg-muted outline-none hover:text-fg focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]">
          Cancel
        </button>
        {busy && !sending && <span className="text-[11px] text-fg-faint">{AFTER_TURN}</span>}
      </div>
      {error && <p role="alert" className="min-w-0 break-words text-[11.5px] text-danger">{error}</p>}
    </div>
  )
}

const MENU_W = 200

export function HeroAccount({ s, move }: { s: Who; move: AccountMove }) {
  const agent = s.agent || 'claude'
  // Asked only when there is something to name, as SubscriptionTag does.
  const wanted = !!s.subscription || hasSubscriptions(agent)
  const { all, loaded } = useSubscriptionList(wanted)
  const colors = useSubColorsOf(all)
  // The menu on the page's top layer, kept inside the inspector, with its
  // keys and closing (lib/useAnchoredMenu, shared with the *N here* pill).
  const { open, setOpen, close, place, button, menu, onKey } = useAnchoredMenu(MENU_W, '[role^="menuitem"]:not([aria-checked="true"]):not([aria-disabled="true"])')

  if (!wanted || !loaded) return null
  const acct = headerAccount(all, agent, s.subscription, canStart(s))
  if (!acct) return null
  // The sidebar's stripe colour beside the name, so the stripe explains itself (lib/subcolor.ts).
  const dot = <SubDot sub={subColorOf(colors, agent, s.subscription)} className="mr-[5px] align-middle" />
  const name = <><span aria-hidden className="text-fg-faint">·</span> <span>{dot}{acct.label}</span></>
  if (!acct.menu) {
    return <span data-hero-account className="shrink-0 whitespace-nowrap text-[12px] leading-[20px] text-fg-muted" title={acct.title}>{name}</span>
  }

  const pick = (c: Choice) => {
    if (c.kind === 'current') { close(true); return }
    if (c.kind === 'move' && move.busy) return
    close(false)
    move.choose(c.sub, 'header')
  }

  return (
    <>
      <button
        ref={button}
        type="button"
        data-hero-account
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={`On ${acct.label}. Move this conversation to another account`}
        title={`${acct.title}. Move this conversation to another account, with its full history`}
        onClick={() => setOpen((o) => !o)}
        onKeyDown={(e) => { if (e.key === 'Escape' && open) { e.preventDefault(); e.stopPropagation(); close(true) } }}
        className="inline-flex shrink-0 items-baseline gap-1 whitespace-nowrap rounded-[5px] border border-[var(--app-hairline)] px-1.5 text-[12px] leading-[18px] text-fg-muted outline-none hover:bg-[var(--app-row-hover)] hover:text-fg focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] aria-expanded:bg-[var(--app-row-hover)] aria-expanded:text-fg"
      >
        {/* A chevron that reads as a control: the 9px ▾ looked like a "·" (owner, 2026-12-02). */}
        <span>{dot}{acct.label}</span><span aria-hidden data-account-chevron className="inline-flex rotate-90 self-center text-fg-muted"><ChevronIcon size={11} /></span>
      </button>
      {open && createPortal(
        <div ref={menu} role="menu" aria-label="Move this conversation" data-account-menu onKeyDown={onKey} style={place ?? { position: 'fixed', visibility: 'hidden' }}
          className="z-30 grid rounded-[8px] border border-border-strong bg-panel p-1 text-[12.5px] shadow-lg">
          <p className="px-2 pb-0.5 pt-1 text-[11px] text-fg-faint">Move this conversation to</p>
          {acct.choices.map((c) => {
            const here = c.kind === 'current'
            const waits = c.kind === 'move' && move.busy
            const note = here ? 'now' : waits ? AFTER_TURN : c.kind === 'move' ? choiceNote(c.sub) : ''
            return (
              <button
                key={`${c.sub.agent}:${c.sub.id}`}
                type="button"
                role="menuitemradio"
                aria-checked={here}
                aria-disabled={waits || undefined}
                data-go={c.kind}
                title={waits ? `Moves ${AFTER_TURN}` : c.kind === 'relay' ? 'A new session, started from a summary of this one you read first: not the same conversation' : c.sub.account || undefined}
                onClick={() => pick(c)}
                className={`flex min-w-0 items-center gap-2.5 rounded-[5px] px-2 py-1 text-left outline-none hover:bg-[var(--app-row-hover)] focus-visible:bg-[var(--app-row-hover)] focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] aria-disabled:cursor-default aria-disabled:opacity-60 ${here ? 'text-fg-muted' : 'text-fg'}`}
              >
                <span aria-hidden className="flex w-[14px] shrink-0 justify-center"><AgentGlyph agent={c.sub.agent || 'claude'} size={13} /></span>
                <span className="min-w-0 flex-1 truncate">{c.text}</span>
                {note && <span className="shrink-0 whitespace-nowrap text-[11px] text-fg-faint">{note}</span>}
                {here && <span aria-hidden className="shrink-0 text-[11px] text-ok">✓</span>}
              </button>
            )
          })}
          {move.computer && (
            <button type="button" role="menuitem" data-go="computer" onClick={() => { close(false); move.computer?.open() }}
              className="mt-1 flex min-w-0 items-center gap-2.5 rounded-[5px] border-t border-[var(--app-hairline)] px-2 py-1 text-left text-fg outline-none hover:bg-[var(--app-row-hover)] focus-visible:bg-[var(--app-row-hover)] focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]">
              <span aria-hidden className="flex w-[14px] shrink-0 justify-center"><ForwardIcon size={13} /></span>
              <span className="min-w-0 flex-1 truncate">{move.computer.label}</span>
            </button>
          )}
        </div>,
        document.body,
      )}
    </>
  )
}
