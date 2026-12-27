/**
 * *Share live view* (ADR-132): one session shown live, read-only, to people
 * with a link. The sheet says what leaves the computer before the link is
 * made, then holds the link, who watches, Remove and Stop sharing. The pill
 * keeps saying a link is out on every screen until it ends.
 */
import { useEffect, useState } from 'react'
import { api, errText, type LiveLogEntry, type LiveRight, type LiveShare, type LiveShareViewer } from '@/lib/api'
import {
  canShareLive, closeLiveShare, dropLiveShare, noteLiveShare, openLiveShare, shareLiveLabel, useLiveShares, useShareTarget, watchingCount, type ShareTarget,
} from '@/lib/liveshare'
import { fmtAgo } from '@/lib/format'
import { useNowFor } from '@/lib/useNow'
import { EyeIcon } from './AppIcons'
import { MenuItem } from './RowMenu'
import { Sheet, SheetButton, SheetField } from './Sheet'
import { dateWords } from '../lib/dateformat'

/** The sidebar row menus' item; nothing where a link cannot be made from. */
export function LiveShareMenuItem({ session, onPick }: { session: ShareTarget; onPick: () => void }) {
  const share = useLiveShares().find((s) => s.session_id === session.id)
  if (!canShareLive()) return null
  return <MenuItem icon={<EyeIcon size={14} />} label={shareLiveLabel(share)} onClick={() => { onPick(); openLiveShare(session) }} />
}

/** The session page's button. */
export function LiveShareButton({ session }: { session: ShareTarget }) {
  const share = useLiveShares().find((s) => s.session_id === session.id)
  if (!canShareLive()) return null
  return (
    <button
      type="button"
      onClick={() => openLiveShare(session)}
      title="Let other people watch this session in a browser, read-only"
      className={`inline-flex items-center gap-1.5 rounded-[6px] border px-2 py-1 text-[12px] hover:text-fg ${share ? 'border-accent text-fg' : 'border-border text-fg-muted'}`}
    >
      <EyeIcon size={13} />
      {shareLiveLabel(share)}
    </button>
  )
}

/** On every screen while a link is out: the owner must not forget one. */
export function LiveSharePill() {
  const shares = useLiveShares()
  if (!canShareLive() || shares.length === 0) return null
  const n = watchingCount(shares)
  const asks = shares.reduce((k, s) => k + (s.suggestions?.length ?? 0), 0)
  // The one people are watching first; its sheet names the others' count.
  const first = shares.find((s) => s.suggestions?.length) ?? shares.find((s) => s.viewers.some((v) => v.watching)) ?? shares[0]!
  return (
    <button
      type="button"
      data-live-share-pill
      onClick={() => openLiveShare({ id: first.session_id, title: first.title })}
      title="A session is shared live by a link. Click to see who is watching, or to stop"
      className="inline-flex items-center gap-1.5 rounded-full border border-accent/60 px-2 text-[11.5px] leading-[18px] text-fg hover:border-accent"
    >
      <span aria-hidden className="h-[6px] w-[6px] rounded-full bg-accent" />
      {shares.length > 1 ? `${shares.length} shared live` : 'Shared live'} · {n} watching{asks > 0 && ` · ${asks} ${asks === 1 ? 'suggestion' : 'suggestions'}`}
    </button>
  )
}

/** The sheet, mounted once per page. */
export function LiveShareHost() {
  const target = useShareTarget()
  const shares = useLiveShares()
  if (!target || !canShareLive()) return null
  const share = shares.find((s) => s.session_id === target.id)
  return (
    <Sheet title="Share live view" label="Share live view" width={540} onClose={closeLiveShare}>
      <div className="grid gap-3.5 px-5 py-4 text-[13.5px] leading-[1.5] text-fg-muted">
        {target.title && <p className="truncate font-medium text-fg" title={target.title}>{target.title}</p>}
        {share ? <Shared key={share.id} share={share} /> : <Create target={target} />}
        {shares.length > (share ? 1 : 0) && (
          <Others shares={shares.filter((s) => s !== share)} />
        )}
      </div>
    </Sheet>
  )
}

const HOURS: readonly (readonly [number, string])[] = [[1, '1 hour'], [4, '4 hours'], [24, '24 hours'], [72, '3 days'], [168, '7 days']]

function Create({ target }: { target: ShareTarget }) {
  const [hours, setHours] = useState(24)
  const [history, setHistory] = useState(true)
  const [cost, setCost] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const create = async () => {
    setBusy(true)
    setErr('')
    try {
      noteLiveShare(await api.startLiveShare(target.id, { hours, history, cost }))
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <p>Anyone with the link can watch this session in a browser as it goes. They can’t type, answer or change anything unless you let them.</p>
      <ul className="m-0 grid list-none gap-1 p-0">
        <li><b className="font-medium text-fg">They see</b> what you and the agent write, one line for each command or file it touches, and what it waits for.</li>
        <li><b className="font-medium text-fg">They don’t see</b> the terminal, what commands print, or the contents of files.</li>
      </ul>
      <p className="rounded-[8px] border border-warn/50 bg-warn/10 px-3 py-2 text-fg">
        Caprock hides the keys and passwords it recognises, and it can’t recognise all of them. Look through the conversation before you send the link.
      </p>
      <SheetField label="The link ends after">
        <select className="input" value={hours} onChange={(e) => setHours(Number(e.target.value))}>
          {HOURS.map(([h, words]) => <option key={h} value={h}>{words}</option>)}
        </select>
      </SheetField>
      <div className="grid gap-2 text-fg">
        <label className="flex items-start gap-2">
          <input type="checkbox" className="mt-[3px] accent-[var(--color-accent)]" checked={history} onChange={(e) => setHistory(e.target.checked)} />
          <span>Include what was said before now</span>
        </label>
        <label className="flex items-start gap-2">
          <input type="checkbox" className="mt-[3px] accent-[var(--color-accent)]" checked={cost} onChange={(e) => setCost(e.target.checked)} />
          <span>Show what the session costs</span>
        </label>
      </div>
      {err && <p role="alert" className="text-danger">{err}</p>}
      <div className="flex flex-wrap items-center gap-3">
        <SheetButton primary disabled={busy} onClick={() => { void create() }}>{busy ? 'Making the link…' : 'Make the link'}</SheetButton>
        <span className="min-w-0 flex-1 basis-[220px] text-[12.5px] text-fg-faint">Encrypted from this computer to their browser. The relay in between can’t read it.</span>
      </div>
    </>
  )
}

function ends(iso: string): string {
  const d = new Date(iso)
  const time = dateWords(d, [], { hour: '2-digit', minute: '2-digit' })
  const today = d.toDateString() === new Date().toDateString()
  return today ? `today at ${time}` : `${dateWords(d, [], { weekday: 'short', day: 'numeric', month: 'short' })} at ${time}`
}

function Shared({ share }: { share: LiveShare }) {
  const [copied, setCopied] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [removed, setRemoved] = useState('')
  const [asking, setAsking] = useState<LiveShareViewer | null>(null)
  const now = useNowFor(Math.max(0, ...share.viewers.map((v) => Date.parse(v.last_seen) || 0)))
  const run = async (act: () => Promise<void>) => {
    setBusy(true)
    setErr('')
    try { await act() } catch (e) { setErr(errText(e)) } finally { setBusy(false) }
  }
  const copy = () => {
    void navigator.clipboard?.writeText(share.link).then(
      () => { setCopied(true); setTimeout(() => setCopied(false), 1500) },
      () => setErr('The browser did not allow copying. Select the link and copy it.'),
    )
  }
  const stop = () => run(async () => {
    await api.stopLiveShare(share.id)
    dropLiveShare(share.id)
    closeLiveShare()
  })
  const change = (act: () => Promise<LiveShare>) => run(async () => { noteLiveShare(await act()) })
  const driver = share.viewers.find((v) => v.id === share.driver)
  const canGive = !!share.team && !!share.can_type
  const remove = (v: LiveShareViewer) => run(async () => {
    noteLiveShare(await api.removeLiveViewer(share.id, v.id))
    setRemoved(v.name)
    setCopied(false)
  })
  return (
    <>
      <p>
        Anyone with this link can watch until <b className="font-medium text-fg">{ends(share.expires_at)}</b>
        {share.history ? ', with what was said before' : ', from when you shared it'}
        {share.cost ? ', and sees the cost' : ''}. It works while this computer is awake.
      </p>
      <div className="flex items-center gap-2">
        <input readOnly aria-label="The link" className="input mono min-w-0 flex-1" value={share.link} onFocus={(e) => e.target.select()} />
        <SheetButton primary onClick={copy}>{copied ? 'Copied' : 'Copy link'}</SheetButton>
      </div>
      {share.status !== 'online' && (
        <p role="status" className="text-warn">
          {share.status === 'connecting' ? 'Connecting to the relay…' : 'This computer can’t reach the relay now, so nobody can open the link. It keeps trying.'}
        </p>
      )}
      {removed && <p role="status" className="text-fg">{removed} can’t watch any more, and the old link lets nobody new in. To invite someone else, copy the new link above.</p>}
      {(share.suggestions ?? []).length > 0 && (
        <section aria-label="Suggestions" className="grid gap-2">
          <h3 className="text-[13px] font-medium text-fg">Suggested messages</h3>
          {share.suggestions!.map((s) => (
            <div key={s.id} className="grid gap-1.5 rounded-[8px] border border-[var(--app-hairline-strong,var(--color-border-strong))] px-3 py-2">
              <span className="text-[12.5px]">{s.name}</span>
              <p className="max-h-[180px] overflow-auto whitespace-pre-wrap text-fg [overflow-wrap:anywhere]">{s.text}</p>
              <div className="flex gap-2">
                <button type="button" disabled={busy} className={SMALL} onClick={() => { void change(() => api.decideSuggestion(share.id, s.id, true)) }}>Send to the session</button>
                <button type="button" disabled={busy} className={SMALL} onClick={() => { void change(() => api.decideSuggestion(share.id, s.id, false)) }}>Don’t send</button>
              </div>
            </div>
          ))}
        </section>
      )}
      {driver && (
        <div role="status" className="flex flex-wrap items-center gap-2 rounded-[8px] border border-accent/60 px-3 py-2 text-fg">
          <span className="min-w-0 flex-1 basis-[220px]">{driver.name} is driving. You can still type here at any time.</span>
          <button type="button" disabled={busy} className={SMALL} onClick={() => { void change(() => api.setLiveDriver(share.id, '')) }}>Take back</button>
        </div>
      )}
      <section aria-label="Who is watching" className="grid gap-1.5">
        <h3 className="text-[13px] font-medium text-fg">Who is watching</h3>
        {share.viewers.length === 0 ? <p>Nobody has opened it yet.</p> : (
          <ul className="m-0 grid list-none gap-0.5 p-0">
            {share.viewers.map((v) => (
              <li key={v.id} className="flex min-h-[30px] flex-wrap items-center gap-2">
                <span aria-hidden className={`h-[7px] w-[7px] shrink-0 rounded-full ${v.watching ? 'bg-ok' : 'bg-fg-faint'}`} />
                <span className="min-w-0 truncate text-fg">{v.name}</span>
                {v.member && <span className="shrink-0 rounded-full border border-ok/60 px-1.5 text-[11.5px] text-fg" title="Your team’s server confirmed who this is">your team</span>}
                <span className="shrink-0 text-[12.5px]">{v.watching ? 'watching now' : `left ${fmtAgo(v.last_seen, now)}`}</span>
                <span className="ml-auto" />
                {v.member && canGive && (
                  <select aria-label={`What ${v.name} can do`} disabled={busy} className="input h-7 w-auto py-0 text-[12.5px]" value={v.right ?? ''} onChange={(e) => {
                    const right = e.target.value as LiveRight | ''
                    if (right === 'control') setAsking(v)
                    else void change(() => api.setLiveRight(share.id, v.id, right))
                  }}>
                    <option value="">Can watch</option>
                    <option value="suggest">Can suggest</option>
                    <option value="control">Can control</option>
                  </select>
                )}
                {v.right === 'control' && v.id !== share.driver && (
                  <button type="button" disabled={busy} className={SMALL} aria-label={`Let ${v.name} drive`} onClick={() => { void change(() => api.setLiveDriver(share.id, v.id)) }}>Let drive</button>
                )}
                <button type="button" disabled={busy} onClick={() => { void remove(v) }} aria-label={`Remove ${v.name}`} className="rounded-[6px] border border-[var(--app-hairline-strong,var(--color-border-strong))] px-2 py-0.5 text-[12.5px] text-fg hover:border-danger hover:text-danger">Remove</button>
              </li>
            ))}
          </ul>
        )}
        {share.viewers.some((v) => !v.member) && <p className="text-[12.5px] text-fg-faint">A name is what the person typed, not proof of who it is{share.team ? ', unless it says “your team”' : ''}.</p>}
        {asking && (
          <div role="alertdialog" aria-label={`Let ${asking.name} control the session`} className="grid gap-2 rounded-[8px] border border-warn/50 bg-warn/10 px-3 py-2 text-fg">
            <p>{asking.name} will be able to send messages to the agent and say Yes or No to what it asks. That means running commands on this computer.</p>
            <div className="flex gap-2">
              <button type="button" disabled={busy} className={SMALL} onClick={() => { const v = asking; setAsking(null); void change(() => api.setLiveRight(share.id, v.id, 'control')) }}>Let them control it</button>
              <button type="button" className={SMALL} onClick={() => setAsking(null)}>Cancel</button>
            </div>
          </div>
        )}
        {share.team && share.can_type && share.viewers.some((v) => !v.member) && (
          <p className="text-[12.5px]">To let a teammate suggest or type, ask them to open this link from their own Caprock: Settings → Teams → <i>Open a live link</i>.</p>
        )}
        {share.team && !share.can_type && share.viewers.length > 0 && <p className="text-[12.5px]">Nobody can type here from afar: this session was not started in Caprock, or it has ended.</p>}
      </section>
      <Log session={share.session_id} stamp={share} />
      {err && <p role="alert" className="text-danger">{err}</p>}
      <div><SheetButton danger disabled={busy} onClick={() => { void stop() }}>Stop sharing</SheetButton></div>
    </>
  )
}

const SMALL = 'rounded-[6px] border border-[var(--app-hairline-strong,var(--color-border-strong))] px-2 py-0.5 text-[12.5px] text-fg hover:border-accent disabled:opacity-50'

/** One line of the log in words. */
export function logLine(e: LiveLogEntry): string {
  const who = e.actor || 'You'
  const them = e.target || ''
  switch (e.action) {
    case 'shared': return 'You shared the session'
    case 'joined': return `${who} joined${e.member ? ', confirmed by your team' : ''}`
    case 'removed': return `You removed ${them}`
    case 'right': return e.text === 'watch' ? `You let ${them} only watch` : `You let ${them} ${e.text}`
    case 'driver': return them ? `${who} let ${them} drive` : e.actor ? `${who} gave the driver’s place back` : 'You took the driver’s place back'
    case 'suggested': return `${who} suggested: ${e.text}`
    case 'accepted': return `You sent ${them}’s suggestion: ${e.text}`
    case 'dropped': return `You did not send ${them}’s suggestion: ${e.text}`
    case 'said': return `${who} wrote: ${e.text}`
    case 'allowed': return `${who} said Yes to ${e.text}`
    case 'denied': return `${who} said No to ${e.text}`
    case 'failed': return e.actor ? `The session did not take that from ${who}` : `The session did not take ${them}’s suggestion`
    case 'stopped': return 'Sharing stopped'
    case 'expired': return 'The link expired'
    default: return `${who}: ${e.action}`
  }
}

/** Who did what, read when it is opened and again with each change of the share. */
function Log({ session, stamp }: { session: string; stamp: LiveShare }) {
  const [open, setOpen] = useState(false)
  const [entries, setEntries] = useState<LiveLogEntry[] | null>(null)
  const [err, setErr] = useState('')
  useEffect(() => {
    if (!open) return
    let on = true
    api.liveLog(session).then((r) => { if (on) setEntries(r.entries) }, (e: unknown) => { if (on) setErr(errText(e)) })
    return () => { on = false }
  }, [open, session, stamp])
  return (
    <section aria-label="Who did what" className="grid gap-1.5">
      <button type="button" aria-expanded={open} onClick={() => setOpen(!open)} className="justify-self-start text-[13px] text-accent hover:underline">{open ? 'Hide who did what' : 'Who did what'}</button>
      {open && err && <p className="text-danger">{err}</p>}
      {open && entries && (
        <ol className="m-0 grid max-h-[220px] list-none gap-1 overflow-auto p-0 text-[12.5px]">
          {entries.map((e) => (
            <li key={e.id} className="flex gap-2">
              <span className="shrink-0 text-fg-faint">{dateWords(new Date(e.ts), [], { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}</span>
              <span className="min-w-0 text-fg [overflow-wrap:anywhere]">{logLine(e)}</span>
            </li>
          ))}
        </ol>
      )}
    </section>
  )
}

/** Links to other sessions, so the one pill leads to every link out. */
function Others({ shares }: { shares: LiveShare[] }) {
  return (
    <section aria-label="Other sessions shared live" className="grid gap-1 border-t border-[var(--app-hairline,var(--color-border))] pt-3">
      <h3 className="text-[13px] font-medium text-fg">Other sessions shared live</h3>
      {shares.map((s) => (
        <p key={s.id} className="flex items-center gap-2">
          <span className="min-w-0 truncate text-fg">{s.title || s.session_id}</span>
          <span className="shrink-0 text-[12.5px]">{watchingCount([s])} watching</span>
          <button type="button" onClick={() => openLiveShare({ id: s.session_id, title: s.title })} className="ml-auto shrink-0 text-[12.5px] text-accent hover:underline">Open</button>
        </p>
      ))}
    </section>
  )
}
