/**
 * "Alpha wants to hand Beta a task on your behalf" — Approve / Decline
 * (ADR-127, .ai/04-ui.md § Hand-overs).
 *
 * One agent session asked (MCP hand_over) to give another session a task
 * with the user's authority. The card shows the task in full, the asker's
 * reason, and the user's own latest prompt to the asker — the question it
 * answers is "did I ask for this?". The user approves with one press, on
 * the computer or a paired phone (amended 2026-12-08: approving every one
 * on the phone was too inconvenient). On the phone the press signs with a
 * key made and kept there (lib/handover), enrolled on its first Approve; on
 * the computer it is one click, which the daemon takes only from this
 * dashboard's own same-origin request. *Always allow A → B* (or anything
 * from one repository to another) also sets a standing rule, so their next
 * hand-overs arrive with no card; the rules are listed, and removed, in
 * Settings → Sessions in one repository.
 *
 * Re-read when a `handover` frame says one was asked for or decided. It
 * never takes focus: a terminal tab keeps the keyboard.
 */
import { useCallback, useEffect, useState } from 'react'
import { api, errText, isPairedDevice, type Handover, type HandoverAlways, type HandoversView } from '@/lib/api'
import { live } from '@/lib/live'
import { useCanControl } from '@/lib/useCanControl'
import { phoneKey, signApproval, TRUST_MINUTES } from '@/lib/handover'

function hhmm(ms: number): string {
  return new Date(ms).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

/** "anything in shop", or "anything from shop to api". */
function repositoryScope(h: Handover): string {
  if (h.from_repository && h.to_repository) return `anything from ${h.from_repository} to ${h.to_repository}`
  return h.repository ? `anything in ${h.repository}` : 'anything in this repository'
}

export function HandOverAsks() {
  const [view, setView] = useState<HandoversView | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [trust, setTrust] = useState(false)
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
  // A new card starts untrusted and without the last one's error.
  const firstId = first?.id ?? 0
  useEffect(() => { setTrust(false); setErr('') }, [firstId])
  if (!view || !first) return null
  const more = view.handovers.filter((h) => h.status === 'pending').length - 1
  const here = view.here
  const paired = isPairedDevice()
  const mayDecline = !paired || canControl
  // A daemon from before the computer approved names no `via`: then only a
  // phone that may approve does.
  const onPhone = here.via ? here.via === 'phone' : paired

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

  const approve = (always: HandoverAlways) => run(async () => {
    const trustMinutes = !always && trust ? TRUST_MINUTES : 0
    if (onPhone) {
      const key = phoneKey()
      if (!key) throw new Error('This phone’s storage keeps nothing (a private window?), so it cannot hold the key that approves.')
      await api.approveHandover(first.id, signApproval(first, key, trustMinutes, always))
      return
    }
    await api.approveHandover(first.id, always ? { trust_minutes: 0, always } : { trust_minutes: trustMinutes })
  })
  const decline = () => run(() => api.declineHandover(first.id))

  const approvers = view.approvers.map((a) => a.name).join(', ')
  return (
    <div
      role="alertdialog"
      aria-label="A session asks to hand another a task on your behalf"
      data-testid="handover-asks"
      className="app-fade-in pointer-events-auto fixed left-1/2 top-3 z-50 grid max-h-[calc(100vh-24px)] w-[460px] max-w-[calc(100vw-24px)] -translate-x-1/2 gap-2.5 overflow-auto rounded-[12px] border border-[var(--app-hairline-strong)] bg-panel p-4 text-[13.5px] text-fg shadow-[0_16px_40px_-16px_rgba(0,0,0,0.5)]"
    >
      <p className="text-[15px] font-semibold">
        <span data-handover-from>{first.from_name}</span> wants to hand <span data-handover-to>{first.to_name}</span> a task on your behalf
      </p>
      <pre data-handover-task className="max-h-[200px] overflow-auto whitespace-pre-wrap rounded-[8px] bg-[var(--app-row-hover)] px-3 py-2 font-[inherit] text-[13px] leading-relaxed text-fg [overflow-wrap:anywhere]">
        {first.task}
      </pre>
      {first.why && <p className="text-fg-muted">Why: {first.why}</p>}
      <p className="text-[12.5px] text-fg-muted" data-handover-prompt>
        {first.owner_prompt
          ? <>Your latest prompt to {first.from_name}: “{first.owner_prompt}”</>
          : <>You have typed nothing into {first.from_name} yet.</>}
      </p>
      <p className="text-[12px] text-fg-faint">
        Approved, it is typed into {first.to_name} as your own message, numbered {first.id}. Waits until {hhmm(first.expires_at)} tomorrow at the latest.
        {more > 0 && ` ${more} more waiting after this one.`}
      </p>
      {here.can_approve ? (
        <label className="flex items-center gap-2 text-[12.5px] text-fg-muted">
          <input type="checkbox" checked={trust} onChange={(e) => setTrust(e.target.checked)} data-handover-trust />
          Also approve {first.from_name} → {first.to_name} for the next hour
        </label>
      ) : (
        <p className="text-[12.5px] text-fg-muted" data-handover-where>
          {here.why}
          {approvers ? ` Approves: ${approvers}.` : ''}
        </p>
      )}
      {err && <p role="alert" className="text-[12.5px] text-danger">{err}</p>}
      <div className="flex flex-wrap items-center justify-end gap-2">
        {mayDecline && (
          <button type="button" disabled={busy} onClick={() => void decline()} className="rounded-[7px] px-2.5 py-1.5 text-[13px] text-fg-muted hover:text-fg disabled:opacity-50">
            Decline
          </button>
        )}
        {here.can_approve && (
          <>
            <button
              type="button"
              disabled={busy}
              onClick={() => void approve('pair')}
              data-handover-always="pair"
              className="min-h-[40px] rounded-[7px] border border-[var(--app-hairline-strong)] px-3 py-1.5 text-[13px] text-fg hover:bg-[var(--app-row-hover)] disabled:opacity-50"
            >
              Always allow {first.from_name} → {first.to_name}
            </button>
            <button type="button" disabled={busy} onClick={() => void approve('')} className="min-h-[40px] rounded-[7px] bg-accent px-4 py-1.5 text-[14px] font-medium text-accent-fg hover:brightness-110 disabled:opacity-50">
              Approve
            </button>
          </>
        )}
      </div>
      {here.can_approve && (
        <p className="text-right text-[12px] text-fg-faint">
          <button type="button" disabled={busy} onClick={() => void approve('repository')} data-handover-always="repository" className="underline-offset-2 hover:text-fg hover:underline disabled:opacity-50">
            Always allow {repositoryScope(first)}
          </button>
          {' · '}rules are listed in Settings → Sessions in one repository
        </p>
      )}
    </div>
  )
}
