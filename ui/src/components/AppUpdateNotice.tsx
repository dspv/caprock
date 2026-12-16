/**
 * The app's update notice (F12, F20): a line in the status strip, beside the
 * version — where the owner looks for it (2026-10-16, translated: "I expect
 * the update result at the bottom right, near the version"). Every check's
 * answer is said here: *Checking for updates…*, *Caprock is up to date* for
 * a few seconds after a check that was asked for, *Couldn't check for
 * updates* with **Retry**, and an update on offer as an amber pill.
 *
 * In the desktop app, when this install can replace itself, a newer release
 * is one click — **Update to vX.Y.Z — Restart** downloads it with progress,
 * verifies its signature, installs it and relaunches; sessions carry on in
 * their pty-hosts while the app and its daemon restart (ADR-042). Where it
 * cannot (a browser, a .deb or .rpm install, a development build) the line
 * opens to the exact command for how Caprock was installed, as before.
 * Either way **Not now** hides that version, with the same key as the
 * dashboard's banner (UpdateBanner).
 *
 * Reading `/v1/update` never touches the network; the daemon's own check
 * (due every 15 minutes, and when the window comes to the front if the last
 * one is ten minutes old — lib/updatesoon; conditional, only while
 * Settings → Updates & privacy → Updates allows it) is what finds a release. The app fetches `latest.json` on a click, or by
 * itself with Update automatically chosen (AppAutoUpdate).
 */
import { useEffect, useRef, useState } from 'react'
import { api, isPairedDevice, type UpdateStatus } from '@/lib/api'
import { appUpdate, inBackground, knownLatest, offerFor, useAppUpdate, useGapRecheck, v, type Offer } from '@/lib/appupdate'
import { UpdateCommands } from './AppUpdateState'
import { everyWhileVisible } from '@/lib/visible'
import { askSoon, onWindowFront } from '@/lib/updatesoon'
import { checkByHand, checkingByHand, reportCheck, useCheckResult } from '@/lib/checkbanner'
import { extTitle } from '@/lib/externalLinks'
import { useAbove } from '@/lib/placeAbove'
import { cardOwnsFailure, updateCard, useUpdateCard } from '@/lib/updatecard'

/** UpdateBanner's key: "not now" in either place hides that version in both. */
export const DISMISS_KEY = 'caprock.update.dismissed'
const POLL_MS = 5 * 60_000
/** How long "up to date" stays after a check the user asked for. */
export const UP_TO_DATE_MS = 6000

/** The commands to offer, app first; empty when no package manager owns either. */
export function upgradeCommands(st: UpdateStatus): { label: string; command: string }[] {
  const out: { label: string; command: string }[] = []
  if (st.app_command) out.push({ label: 'The app', command: st.app_command })
  if (st.command && st.command !== st.app_command) out.push({ label: st.app_command ? 'The daemon' : 'Caprock', command: st.command })
  return out
}

function readDismissed(): string {
  try { return localStorage.getItem(DISMISS_KEY) ?? '' } catch { return '' }
}

/** The daemon's release check as this page sees it: `/v1/update`, read on
 *  mount and every five minutes while visible (no network I/O there). When
 *  the window gains focus or is shown and the last check is ten minutes old,
 *  it asks the daemon for a fresh one (lib/updatesoon). Not on a paired
 *  device, which cannot update the computer. */
export function useUpdateStatus(): UpdateStatus | undefined {
  const [st, setSt] = useState<UpdateStatus>()
  const last = useRef<UpdateStatus | undefined>(undefined)
  useEffect(() => {
    if (isPairedDevice()) return
    let alive = true
    const take = (s: UpdateStatus | undefined) => { if (alive && s) { last.current = s; setSt(s) } }
    const load = () => { api.update().then(take).catch(() => { /* an older daemon: nothing to say */ }) }
    load()
    const stop = everyWhileVisible(load, POLL_MS)
    const offFront = onWindowFront(() => { void askSoon(last.current)?.then(take) })
    return () => { alive = false; stop(); offFront() }
  }, [])
  return st
}

export function AppUpdateNotice() {
  const st = useUpdateStatus()
  const info = useAppUpdate()
  // The strip is always there: the gap is re-checked with no panel open, so
  // *vX is being prepared* turns into the update by itself (owner, 2026-12-15).
  useGapRecheck(info, st)
  const [dismissed, setDismissed] = useState(readDismissed)
  const [open, setOpen] = useState(false)
  // "Up to date" and a failure the user waved away stay hidden until the
  // updater moves again.
  const [settled, setSettled] = useState(false)
  // The app's own check failed (the phase went checking → failed): said as
  // a failed check with Retry, not as a failed install. Not for Update
  // automatically's background fetch, which retries by itself.
  const [checkFailed, setCheckFailed] = useState(false)
  // A check by hand where the app cannot replace itself answers through
  // lib/checkbanner: checking, up to date or failed.
  const byHand = useCheckResult()
  const [retrying, setRetrying] = useState(false)
  const box = useRef<HTMLSpanElement>(null)
  // The details open right above the notice, moved in from the window's edge (lib/placeAbove).
  const place = useAbove(box, 400, open)
  const card = useUpdateCard()

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => { if (!box.current?.contains(e.target as Node)) setOpen(false) }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false) }
    window.addEventListener('mousedown', onDown, true)
    window.addEventListener('keydown', onKey, true)
    return () => {
      window.removeEventListener('mousedown', onDown, true)
      window.removeEventListener('keydown', onKey, true)
    }
  }, [open])
  const phase = info?.phase
  const prevPhase = useRef(phase)
  useEffect(() => {
    const was = prevPhase.current
    prevPhase.current = phase
    setSettled(false)
    setCheckFailed(phase === 'failed' && was === 'checking' && !inBackground())
    // A check the user asked for is answered even for a version they said
    // "not now" to.
    if (phase === 'checking') setDismissed('')
    // A failed install opens its own explanation; a failed check says so
    // in the strip, with Retry.
    // Not while the update card holds it: folded, the strip's item says it.
    if (phase === 'failed' && was !== 'checking' && !checkingByHand() && !cardOwnsFailure()) setOpen(true)
    if (phase !== 'up_to_date') return
    const t = window.setTimeout(() => setSettled(true), UP_TO_DATE_MS)
    return () => window.clearTimeout(t)
  }, [phase])

  // *Up to date* from a check by hand goes after a few seconds; a failure
  // stays until Retry or ×.
  useEffect(() => {
    if (byHand) setSettled(false)
    if (byHand?.kind !== 'up_to_date') return
    const t = window.setTimeout(() => reportCheck(null), UP_TO_DATE_MS)
    return () => window.clearTimeout(t)
  }, [byHand])

  const retry = async () => {
    setRetrying(true)
    setCheckFailed(false)
    try { await checkByHand() } finally { setRetrying(false) }
  }
  const failedCheck = (msg: string) => (
    <span role="alert" className="inline-flex items-center gap-1.5" title={msg}>
      <span className="text-warn">Couldn&apos;t check for updates</span>
      <button type="button" onClick={() => void retry()} disabled={retrying} className="text-accent hover:underline disabled:opacity-50">
        {retrying ? 'Checking…' : 'Retry'}
      </button>
      <button type="button" aria-label="Close" onClick={() => { setCheckFailed(false); setSettled(true); reportCheck(null) }} className="px-0.5 text-fg-faint hover:text-fg">×</button>
    </span>
  )

  // The update card folded into the strip for this version (lib/updatecard):
  // its compact item stands in for this line, and a click unfolds the card.
  const cardOffer = offerFor(info, st, '')
  const cardNext = cardOffer.kind === 'install' || cardOffer.kind === 'progress' || cardOffer.kind === 'installing' ? cardOffer.next : ''
  if (cardNext && card.folded === cardNext) return <FoldedUpdate offer={cardOffer} ready={info?.phase === 'ready'} />
  if (cardOffer.kind === 'failed' && cardOwnsFailure(card)) {
    // Open, the card shows the error itself.
    if (card.error) return null
    return <FoldedUpdate offer={cardOffer} next={card.lastNext} />
  }

  let offer = offerFor(info, st, dismissed)
  // An update on offer, a download or an install outranks a check's answer.
  if (offer.kind === 'none' || offer.kind === 'up_to_date' || offer.kind === 'failed') {
    if (offer.kind === 'failed' && checkFailed) return settled ? null : failedCheck(offer.error)
    if (byHand?.kind === 'checking') offer = { kind: 'checking' }
    else if (byHand?.kind === 'failed') return failedCheck(byHand.error)
    else if (byHand?.kind === 'up_to_date' && offer.kind !== 'failed') offer = { kind: 'up_to_date', version: byHand.version }
  }
  if (offer.kind === 'none' || (settled && (offer.kind === 'up_to_date' || offer.kind === 'failed'))) return null

  const dismiss = (version?: string) => {
    if (version) {
      try { localStorage.setItem(DISMISS_KEY, version) } catch { /* hidden for this page only */ }
      setDismissed(version)
    }
    setSettled(true)
    setOpen(false)
  }

  switch (offer.kind) {
    case 'checking':
      return <span role="status" className="text-fg-muted">Checking for updates…</span>
    case 'up_to_date':
      return <span role="status" className="text-fg-muted" title={`Caprock ${offer.version} is the newest release`}>Caprock is up to date</span>
    case 'progress':
      return (
        <span role="status" className="inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap text-fg-muted" title="Downloading in the background; sessions keep running">
          Downloading {offer.next}
          <span className="relative h-[4px] w-[46px] overflow-hidden rounded-full bg-[var(--app-hairline-strong)]">
            <span className="absolute inset-y-0 left-0 rounded-full bg-accent transition-[width] duration-200" style={{ width: `${offer.pct ?? 8}%` }} />
          </span>
          {offer.pct !== null && <span className="num text-fg">{offer.pct}%</span>}
        </span>
      )
    case 'installing':
      return <span role="status" className="whitespace-nowrap text-fg-muted">Installing {offer.next} — restarting…</span>
    case 'preparing':
      // Released, its app update not uploaded yet: nothing to click, and
      // never the older bundle under this version's name (lib/appupdate).
      return (
        <span role="status" data-update-preparing className="whitespace-nowrap text-fg-muted"
          title={`Caprock ${offer.latest} is out; its app update is not ready yet. Caprock checks again by itself.`}>
          {offer.latest} is being prepared
        </span>
      )
    default:
      break
  }

  const latest = offer.kind === 'install' ? offer.next : offer.kind === 'commands' ? offer.latest : st?.latest
  const commands = st ? upgradeCommands(st) : []
  const current = info ? v(info.version) : st?.current

  return (
    <span ref={box} className="relative inline-flex shrink-0 items-center gap-1 whitespace-nowrap">
      {offer.kind === 'install' && (
        <>
          <button
            type="button"
            onClick={() => { setOpen(false); void appUpdate.install(knownLatest(st)) }}
            data-update-offer
            className="shrink-0 whitespace-nowrap rounded-full border border-accent/60 bg-accent/15 px-2 leading-[18px] font-medium text-accent hover:bg-accent/25"
            title={`Download Caprock ${offer.next}, check its signature, install it and restart. Sessions keep running.`}
          >
            Update to {offer.next} — Restart
          </button>
          <button
            type="button"
            onClick={() => setOpen((o) => !o)}
            aria-expanded={open}
            aria-label="More about this update"
            className="px-0.5 text-fg-faint hover:text-fg"
          >
            ▾
          </button>
        </>
      )}
      {offer.kind === 'commands' && (
        <button
          type="button"
          onClick={() => setOpen((o) => !o)}
          aria-expanded={open}
          data-update-offer
          className="shrink-0 whitespace-nowrap rounded-full border border-accent/60 bg-accent/15 px-2 leading-[18px] font-medium text-accent hover:bg-accent/25"
          title={`Caprock ${offer.latest} is available — you are on ${current}`}
        >
          {offer.latest} is out
        </button>
      )}
      {offer.kind === 'failed' && (
        <button type="button" onClick={() => setOpen((o) => !o)} aria-expanded={open} className="text-warn hover:underline">
          Update failed
        </button>
      )}
      {open && (
        <div
          role="dialog"
          aria-label={offer.kind === 'failed' ? 'The update did not install' : `Caprock ${latest}`}
          style={place}
          className="app-fade-in z-40 grid gap-2.5 overflow-y-auto whitespace-normal rounded-[10px] border border-[var(--app-hairline-strong)] bg-panel p-3 text-[12px] text-fg shadow-[0_16px_40px_-16px_rgba(0,0,0,0.5)]"
        >
          {offer.kind === 'failed' ? (
            <>
              <p><span className="font-medium">The update did not install.</span> Caprock {current} keeps running.</p>
              <p className="break-words text-fg-muted">{offer.error}</p>
            </>
          ) : (
            <p>
              <span className="font-medium">Caprock {latest}</span> is available — you&apos;re on <span className="mono">{current}</span>.
              {offer.kind === 'install' && ' Restarting keeps every session running.'}
            </p>
          )}
          {offer.kind === 'commands' && info?.blocked && <p className="text-fg-muted">{info.blocked}</p>}
          {/* The commands where this install cannot replace itself, and as
            * the other way under a failed update; never over the app's own
            * check, download or install (lib/AppUpdateState, owner 2026-11-23). */}
          {offer.kind === 'commands' && (commands.length > 0
            ? <UpdateCommands commands={commands} />
            : !info?.blocked && <p className="text-fg-muted">Download it from the release page.</p>)}
          {offer.kind === 'failed' && <UpdateCommands commands={commands} fallback />}
          <div className="flex items-center gap-2">
            <a className="link text-[12px]" href={st?.url ?? 'https://github.com/dspv/caprock/releases/latest'} target="_blank" title={extTitle()} rel="noreferrer">
              {offer.kind === 'failed' ? 'release page' : 'what’s new'}
            </a>
            {offer.kind === 'failed' && (
              <button type="button" onClick={() => { setOpen(false); void appUpdate.install(knownLatest(st)) }} className="ml-auto rounded-[6px] border border-accent/50 bg-accent/10 px-2 py-0.5 text-[11.5px] text-accent hover:bg-accent/20">
                Try again
              </button>
            )}
            <button
              type="button"
              onClick={() => dismiss(offer.kind === 'failed' ? undefined : latest)}
              className={`${offer.kind === 'failed' ? '' : 'ml-auto '}rounded-[6px] border border-[var(--app-hairline-strong)] px-2 py-0.5 text-[11.5px] text-fg-muted hover:text-fg`}
            >
              Not now
            </button>
          </div>
        </div>
      )}
    </span>
  )
}

/**
 * The update card folded into the strip (lib/updatecard; owner 2026-10-22,
 * after Orca): *↓ 0.149.0 · 22%* with a thin bar under it while it
 * downloads, *0.149.0 ready · Restart* once it is held, *0.149.0 ·
 * restarting…* while it installs, and the failure in the warn colour. A
 * click unfolds the card (on the error, after a failure); nothing here
 * installs, and the card never unfolds by itself.
 */
function FoldedUpdate({ offer, ready = false, next = '' }: { offer: Offer; ready?: boolean; next?: string }) {
  const version = (offer.kind === 'install' || offer.kind === 'progress' || offer.kind === 'installing' ? offer.next : next).replace(/^v/, '')
  const failed = offer.kind === 'failed'
  let text: string
  let title: string
  switch (offer.kind) {
    case 'progress':
      text = `↓ ${version}${offer.pct !== null ? ` · ${offer.pct}%` : ''}`
      title = 'Downloading in the background; sessions keep running. Click to show the update card.'
      break
    case 'installing':
      text = `${version} · restarting…`
      title = `Installing Caprock ${version}; the app restarts in a moment`
      break
    case 'failed':
      text = `${version} failed`
      title = `The update did not install: ${offer.error}. Click for the reason and Try again.`
      break
    default:
      text = ready ? `${version} ready · Restart` : `${version} · Update`
      title = ready ? `Caprock ${version} is downloaded and verified. Click to show the update card.` : `Caprock ${version} is available. Click to show the update card.`
  }
  return (
    <button
      type="button"
      data-update-folded={offer.kind === 'install' ? (ready ? 'ready' : 'install') : offer.kind}
      onClick={() => updateCard.unfold(failed)}
      title={title}
      className={`relative inline-flex items-center whitespace-nowrap pb-[3px] pt-[2px] leading-[16px] ${failed ? 'text-warn' : ready ? 'text-accent' : 'text-fg-muted hover:text-fg'}`}
    >
      <span className="num">{text}</span>
      {offer.kind === 'progress' && (
        <span aria-hidden="true" className="absolute inset-x-0 bottom-0 h-[2px] overflow-hidden rounded-full bg-[var(--app-hairline-strong)]">
          <span data-update-folded-bar className="absolute inset-y-0 left-0 rounded-full bg-accent transition-[width] duration-200" style={{ width: `${offer.pct ?? 8}%` }} />
        </span>
      )}
    </button>
  )
}
