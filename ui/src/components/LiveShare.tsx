/**
 * *Share live view* (ADR-132): one session shown live, read-only, to people
 * with a link. The sheet says what leaves the computer before the link is
 * made, then holds the link, who watches, Remove and Stop sharing. The pill
 * keeps saying a link is out on every screen until it ends.
 */
import { useState } from 'react'
import { api, errText, type LiveShare, type LiveShareViewer } from '@/lib/api'
import {
  canShareLive, closeLiveShare, dropLiveShare, noteLiveShare, openLiveShare, shareLiveLabel, useLiveShares, useShareTarget, watchingCount, type ShareTarget,
} from '@/lib/liveshare'
import { fmtAgo } from '@/lib/format'
import { useNowFor } from '@/lib/useNow'
import { EyeIcon } from './AppIcons'
import { MenuItem } from './RowMenu'
import { Sheet, SheetButton, SheetField } from './Sheet'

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
  // The one people are watching first; its sheet names the others' count.
  const first = shares.find((s) => s.viewers.some((v) => v.watching)) ?? shares[0]!
  return (
    <button
      type="button"
      data-live-share-pill
      onClick={() => openLiveShare({ id: first.session_id, title: first.title })}
      title="A session is shared live by a link. Click to see who is watching, or to stop"
      className="inline-flex items-center gap-1.5 rounded-full border border-accent/60 px-2 text-[11.5px] leading-[18px] text-fg hover:border-accent"
    >
      <span aria-hidden className="h-[6px] w-[6px] rounded-full bg-accent" />
      {shares.length > 1 ? `${shares.length} shared live` : 'Shared live'} · {n} watching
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
      <p>Anyone with the link can watch this session in a browser as it goes. They can’t type, answer or change anything.</p>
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
  const time = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  const today = d.toDateString() === new Date().toDateString()
  return today ? `today at ${time}` : `${d.toLocaleDateString([], { weekday: 'short', day: 'numeric', month: 'short' })} at ${time}`
}

function Shared({ share }: { share: LiveShare }) {
  const [copied, setCopied] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [removed, setRemoved] = useState('')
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
  const remove = (v: LiveShareViewer) => run(async () => {
    noteLiveShare(await api.removeLiveViewer(share.id, v.id))
    setRemoved(v.name)
    setCopied(false)
  })
  return (
    <>
      <p>
        Anyone with this link can watch, read-only, until <b className="font-medium text-fg">{ends(share.expires_at)}</b>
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
      <section aria-label="Who is watching" className="grid gap-1.5">
        <h3 className="text-[13px] font-medium text-fg">Who is watching</h3>
        {share.viewers.length === 0 ? <p>Nobody has opened it yet.</p> : (
          <ul className="m-0 grid list-none gap-0.5 p-0">
            {share.viewers.map((v) => (
              <li key={v.id} className="flex min-h-[30px] items-center gap-2">
                <span aria-hidden className={`h-[7px] w-[7px] shrink-0 rounded-full ${v.watching ? 'bg-ok' : 'bg-fg-faint'}`} />
                <span className="min-w-0 truncate text-fg">{v.name}</span>
                <span className="shrink-0 text-[12.5px]">{v.watching ? 'watching now' : `left ${fmtAgo(v.last_seen, now)}`}</span>
                <button type="button" disabled={busy} onClick={() => { void remove(v) }} aria-label={`Remove ${v.name}`} className="ml-auto rounded-[6px] border border-[var(--app-hairline-strong,var(--color-border-strong))] px-2 py-0.5 text-[12.5px] text-fg hover:border-danger hover:text-danger">Remove</button>
              </li>
            ))}
          </ul>
        )}
        {share.viewers.length > 0 && <p className="text-[12.5px] text-fg-faint">A name is what the person typed, not proof of who it is.</p>}
      </section>
      {err && <p role="alert" className="text-danger">{err}</p>}
      <div><SheetButton danger disabled={busy} onClick={() => { void stop() }}>Stop sharing</SheetButton></div>
    </>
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
