/**
 * "Alpha hands Beta a task" — Decline / Always allow / Approve (ADR-127,
 * .ai/04-ui.md § Hand-overs).
 *
 * One agent session asked (MCP hand_over) to give another session a task
 * with the user's authority. The card is short (owner, 2026-12-10,
 * translated: "short and super clear, with concrete buttons and key
 * shortcuts; the content hidden in a toggle — nobody reads it anyway"): one
 * line naming the two sessions, the task clamped to two lines, and a closed
 * *Details* holding the task in full, the asker's reason, the user's own
 * latest prompt to the asker ("did I ask for this?"), when it expires, how
 * many more wait, and *Always allow anything in/from a repository*. Three
 * buttons, each with its key: *Decline*, *Always allow* (approves and sets a
 * standing rule for the pair, so their next hand-overs arrive with no card;
 * rules are listed, and removed, in Settings → Agents → Sessions in one repository)
 * and *Approve*. On the phone a press signs with a key made and kept there
 * (lib/handover), enrolled on its first Approve; on the computer it is one
 * click, which the daemon takes only from this dashboard's own same-origin
 * request.
 *
 * Re-read when a `handover` frame says one was asked for or decided. It
 * never takes focus: a terminal tab keeps the keyboard, so the keys
 * (lib/handover handoverKey) are read on window in the capture phase while
 * a card shows, and only for a user who may press the button.
 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errText, isPairedDevice, type Handover, type HandoverAlways, type HandoversView } from '@/lib/api'
import { isMacPlatform } from '@/lib/appmode'
import { live } from '@/lib/live'
import { useCanControl } from '@/lib/useCanControl'
import {
  HANDOVER_ALWAYS_KEY, HANDOVER_APPROVE_KEY, HANDOVER_DECLINE_KEY, handoverKey, handoverKeyLabel, phoneKey, signApproval, taskHeadline,
} from '@/lib/handover'
import { KeyChip } from './Sheet'
import { HandOverStatus } from './HandOverStatus'

function hhmm(ms: number): string {
  return new Date(ms).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

/** "anything in shop", or "anything from shop to api". */
function repositoryScope(h: Handover): string {
  if (h.from_repository && h.to_repository) return `anything from ${h.from_repository} to ${h.to_repository}`
  return h.repository ? `anything in ${h.repository}` : 'anything in this repository'
}

/** Whether a key was pressed inside another dialog (a sheet's ⌘↩ is the sheet's). */
function inOtherDialog(t: EventTarget | null): boolean {
  return t instanceof Element && !!t.closest('[role="dialog"], [aria-modal="true"]')
}

export function HandOverAsks() {
  const [view, setView] = useState<HandoversView | null>(null)
  const [busy, setBusy] = useState(false)
  // Details' state and the error belong to the card they were made on (its
  // id), so a new card is drawn closed and clean in its first frame. A reset
  // in an effect left one frame with the old card's Details open on the new
  // card, which a test reading the DOM right after the new text could see.
  const [errOf, setErrOf] = useState<{ id: number; text: string }>({ id: 0, text: '' })
  const [openId, setOpenId] = useState(0)
  const canControl = useCanControl()

  const read = useCallback(() => {
    api.handovers('pending').then(
      // Anything but the shape (an older daemon's page, a stub) is nothing to show.
      (v) => setView(v && Array.isArray(v.handovers) && Array.isArray(v.approvers) && v.here ? v : null),
      () => { /* the daemon is away, or a viewer; the next frame asks again */ },
    )
  }, [])

  useEffect(() => {
    read()
    return live.onFrame((f) => {
      if (f.type === 'handover' || f.type === 'reset') read()
    })
  }, [read])

  const first = view?.handovers.find((h) => h.status === 'pending')
  // A new card starts with Details closed and without the last one's error.
  const firstId = first?.id ?? 0
  const open = openId !== 0 && openId === firstId
  const err = errOf.id === firstId ? errOf.text : ''
  const setErr = (text: string) => setErrOf({ id: firstId, text })

  const here = view?.here
  const paired = isPairedDevice()
  const mayDecline = !paired || canControl
  // A daemon from before the computer approved names no `via`: then only a
  // phone that may approve does.
  const onPhone = here?.via ? here.via === 'phone' : paired

  const run = async (act: () => Promise<unknown>) => {
    setBusy(true)
    setErr('')
    try {
      await act()
      read()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  // The hour's trust is no longer offered here: every press sends 0.
  const approve = (h: Handover, always: HandoverAlways) => run(async () => {
    if (onPhone) {
      const key = phoneKey()
      if (!key) throw new Error('This phone’s storage keeps nothing (a private window?), so it cannot hold the key that approves.')
      await api.approveHandover(h.id, signApproval(h, key, 0, always))
      return
    }
    await api.approveHandover(h.id, always ? { trust_minutes: 0, always } : { trust_minutes: 0 })
  })
  const decline = (h: Handover) => run(() => api.declineHandover(h.id))

  // The keys act on the card as drawn now; a ref keeps one listener for its life.
  const act = useRef<(k: 'approve' | 'always' | 'decline') => boolean>(() => false)
  act.current = (k) => {
    if (!first || !here || busy) return false
    if (k === 'decline') {
      if (!mayDecline) return false
      void decline(first)
      return true
    }
    if (!here.can_approve) return false
    void approve(first, k === 'always' ? 'pair' : '')
    return true
  }
  // One listener from mount, not from the card's first frame: registered in
  // an effect keyed on the card, a key pressed right after the card was drawn
  // could land before the listener existed. With no card act() says no, so
  // the key goes through untouched.
  useEffect(() => {
    const isMac = isMacPlatform()
    const onKey = (e: KeyboardEvent) => {
      const k = handoverKey(e, isMac)
      if (!k || e.repeat || inOtherDialog(e.target)) return
      if (!act.current(k)) return
      e.preventDefault()
      e.stopPropagation()
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [])

  if (!view || !first || !here) return <HandOverStatus />
  const more = view.handovers.filter((h) => h.status === 'pending').length - 1
  const headline = taskHeadline(first.task)
  const approvers = view.approvers.map((a) => a.name).join(', ')
  const pair = `${first.from_name} → ${first.to_name}`
  // On a phone the card is a sheet at the bottom over a dimmed screen, clear
  // of the notch and the home indicator: at the top it sat under the status
  // bar, its first line cut off, and read as a banner (owner, 2026-12-23, on
  // iOS). From 640px up, the floating card at the top as before, the page
  // under it still usable; the safe area is kept there too, for an iPad.
  // Inside (owner, 2026-12-24, translated: "it looks bad on the phone, and
  // on the Mac it does not read clearly either"): a *Hand-over* label and
  // the route, the task in its own box with Full text inside it, why, and
  // what Approve does. Key chips only where a keyboard is (not on a touch
  // screen); on a phone the buttons are full width, Approve on top.
  return (
    <div
      data-handover-layer
      className="app-fade-in fixed inset-0 z-50 flex items-end justify-center bg-black/50 px-3 pb-[max(12px,env(safe-area-inset-bottom))] pt-[max(12px,env(safe-area-inset-top))] sm:pointer-events-none sm:bottom-auto sm:items-start sm:bg-transparent sm:pb-0"
    >
    <div
      role="alertdialog"
      aria-label={`${first.from_name} hands ${first.to_name} a task`}
      data-testid="handover-asks"
      className="pointer-events-auto grid max-h-[calc(100dvh-24px-env(safe-area-inset-top)-env(safe-area-inset-bottom))] w-[480px] max-w-full gap-2.5 overflow-auto rounded-[14px] border border-border-strong bg-panel p-4 text-[13.5px] text-fg shadow-[0_16px_40px_-16px_rgba(0,0,0,0.5)] sm:rounded-[12px]"
    >
      <div className="flex min-w-0 items-center gap-2">
        <span data-handover-label className="shrink-0 rounded-[5px] bg-accent/15 px-1.5 py-px text-[11px] font-semibold uppercase tracking-[0.06em] text-accent">Hand-over</span>
        <p data-handover-route className="min-w-0 truncate text-[13px] text-fg-muted">
          <span data-handover-from className="font-medium text-fg">{first.from_name}</span>
          {' → '}
          <span data-handover-to className="font-medium text-fg">{first.to_name}</span>
        </p>
      </div>
      <div className="grid gap-2 rounded-[10px] border border-border bg-fg/[0.04] px-3.5 py-3">
        <p data-handover-summary className="line-clamp-4 text-[16px] font-medium leading-snug text-fg [overflow-wrap:anywhere]">{headline.head}</p>
        <details
          data-handover-details
          open={open}
          onToggle={(e) => setOpenId(e.currentTarget.open ? firstId : 0)}
          className="text-[12.5px] text-fg-muted"
        >
          <summary className="cursor-pointer select-none text-fg-muted hover:text-fg">{headline.more ? 'Full text' : 'Details'}</summary>
          <div className="mt-2 grid gap-2">
            <pre data-handover-task className="max-h-[320px] overflow-auto whitespace-pre-wrap rounded-[8px] bg-panel px-3 py-2 font-[inherit] text-[13px] leading-relaxed text-fg [overflow-wrap:anywhere]">
              {first.task}
            </pre>
            <p data-handover-prompt>
              {first.owner_prompt
                ? <>Your latest prompt to {first.from_name}: “{first.owner_prompt}”</>
                : <>You have typed nothing into {first.from_name} yet.</>}
            </p>
            <p className="text-[12px] text-fg-faint">
              Approved, it is typed into {first.to_name} as your own message, numbered {first.id}. Waits until {hhmm(first.expires_at)} tomorrow at the latest.
              {more > 0 && ` ${more} more waiting after this one.`}
            </p>
            {here.can_approve && (
              <p className="text-[12px] text-fg-faint">
                <button type="button" disabled={busy} onClick={() => void approve(first, 'repository')} data-handover-always="repository" className="underline-offset-2 hover:text-fg hover:underline disabled:opacity-50">
                  Always allow {repositoryScope(first)}
                </button>
                {' · '}rules are listed in Settings → Agents → Sessions in one repository
              </p>
            )}
          </div>
        </details>
      </div>
      {first.why && (
        <p className="line-clamp-3 text-[13px] text-fg-muted [overflow-wrap:anywhere]">
          <span className="text-fg-faint">Why: </span><span data-handover-why>{first.why}</span>
        </p>
      )}
      {here.can_approve && (
        <p data-handover-means className="text-[12.5px] text-fg-faint">
          Approve, and {first.to_name} gets it as a message from you.{more > 0 ? ` ${more} more after this one.` : ''}
        </p>
      )}
      {!here.can_approve && (
        <p className="text-[12.5px] text-fg-muted" data-handover-where>
          {here.why}
          {approvers ? ` Approves: ${approvers}.` : ''}
        </p>
      )}
      {err && <p role="alert" className="text-[12.5px] text-danger">{err}</p>}
      {(mayDecline || here.can_approve) && (
        <div data-handover-buttons className="flex flex-col-reverse gap-2 sm:flex-row sm:flex-wrap sm:items-center sm:justify-end">
          {mayDecline && (
            <button
              type="button"
              disabled={busy}
              onClick={() => void decline(first)}
              data-handover-decline
              className="inline-flex min-h-[44px] w-full items-center justify-center gap-2 rounded-[8px] px-2.5 py-1 text-[14px] text-fg-muted sm:min-h-[40px] sm:w-auto sm:text-[13.5px] hover:bg-fg/[0.06] hover:text-fg disabled:opacity-50"
            >
              Decline
              <span data-handover-keys className="contents pointer-coarse:hidden"><KeyChip>{handoverKeyLabel(HANDOVER_DECLINE_KEY)}</KeyChip></span>
            </button>
          )}
          {here.can_approve && (
            <>
              <button
                type="button"
                disabled={busy}
                onClick={() => void approve(first, 'pair')}
                data-handover-always="pair"
                title={`Approve and never ask again for ${pair}`}
                className="inline-flex min-h-[44px] w-full items-center justify-center gap-2 rounded-[8px] border border-border-strong px-3 py-1 text-[14px] text-fg sm:min-h-[40px] sm:w-auto sm:text-[13.5px] hover:bg-fg/[0.06] disabled:opacity-50"
              >
                Always allow
                <span data-handover-keys className="contents pointer-coarse:hidden"><KeyChip>{handoverKeyLabel(HANDOVER_ALWAYS_KEY)}</KeyChip></span>
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => void approve(first, '')}
                data-handover-approve
                className="inline-flex min-h-[48px] w-full items-center justify-center gap-2 rounded-[8px] bg-accent px-3.5 py-1 text-[15px] font-semibold sm:min-h-[40px] sm:w-auto sm:text-[14px] text-bg hover:brightness-110 disabled:opacity-50"
              >
                Approve
                <span data-handover-keys className="contents pointer-coarse:hidden"><KeyChip primary>{handoverKeyLabel(HANDOVER_APPROVE_KEY)}</KeyChip></span>
              </button>
            </>
          )}
        </div>
      )}
    </div>
    </div>
  )
}
