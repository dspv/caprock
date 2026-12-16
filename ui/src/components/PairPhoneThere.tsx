/**
 * *Pair your phone with <computer> too* on a linked computer's page (OQ-33,
 * decided 2026-11-28; offered while the link is up since 2026-11-30, because
 * caprock.dev/servers tells buyers to pair the phone with the server as
 * well). **Connect a phone to <name>** asks that computer, through the
 * end-to-end link, for an ordinary phone code — a viewer's, or a
 * controller's when *It can control sessions* is ticked, never a computer's
 * — and draws its QR with Settings → Phone's own CodeView. The phone pairs
 * with that computer directly, through its relay, and shows up in the list
 * below, read from it. Cancel withdraws the code there.
 *
 * A Caprock there from before the route answers 404: one line says to
 * update it, and nothing else is drawn.
 */
import { useEffect, useRef, useState } from 'react'
import type { Machine } from '@/lib/machines'
import type { PairedDevice } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { useNow } from '@/lib/useNow'
import { fmtAgo } from '@/lib/format'
import { pairPhoneApi, pairPhoneError, tooOld } from '@/lib/pairphone'
import { CodeView, readAllowType } from './Pairing'

const BUTTON = 'h-9 w-fit rounded-[8px] bg-accent px-4 text-[13.5px] font-semibold text-panel hover:brightness-110 disabled:opacity-50'

export function PairPhoneThere({ m }: { m: Pick<Machine, 'id' | 'name'> }) {
  const [fast, setFast] = useState(false)
  const phones = useApi(() => pairPhoneApi.phones(m.id), [m.id], { live: false, intervalMs: fast ? 1500 : 15_000 })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [allowType, setAllowType] = useState(readAllowType)
  const [codeUntil, setCodeUntil] = useState(0)
  const [joined, setJoined] = useState('')
  const now = useNow(1000)
  const s = phones.data
  const code = s?.code ?? ''

  useEffect(() => {
    setFast(Boolean(code))
    if (code && s?.expires_in_sec) setCodeUntil(Date.now() + s.expires_in_sec * 1000)
  }, [code, s?.expires_in_sec])

  // A phone that appears while the code is on screen is the one that scanned it.
  const known = useRef<Set<string> | null>(null)
  useEffect(() => {
    if (!s) return
    const ids = new Set(s.devices.map((d) => d.id))
    if (known.current) {
      const fresh = s.devices.find((d) => !known.current!.has(d.id))
      if (fresh) setJoined(fresh.name)
    }
    known.current = ids
  }, [s])

  if (phones.error && tooOld(phones.error)) {
    return (
      <section aria-label={`Pair your phone with ${m.name}`} data-pair-phone-there="old" className="rounded-[10px] border border-border bg-panel px-5 py-4 text-[12.5px] text-fg-muted">
        To pair your phone with {m.name} too, update Caprock there first.
      </section>
    )
  }
  if (!s) return null

  async function act(fn: () => Promise<unknown>) {
    setBusy(true)
    setError('')
    try {
      await fn()
      phones.refresh()
    } catch (e) {
      setError(pairPhoneError(e, m.name))
    } finally {
      setBusy(false)
    }
  }
  const showCode = () => act(async () => {
    setJoined('')
    const r = await pairPhoneApi.code(m.id, allowType ? 'controller' : 'viewer')
    setCodeUntil(Date.now() + r.expires_in_sec * 1000)
  })
  const cancel = () => act(async () => {
    await pairPhoneApi.cancel(m.id)
    setCodeUntil(0)
  })

  const secondsLeft = codeUntil ? Math.max(0, Math.ceil((codeUntil - now) / 1000)) : 0
  const remote = s.remote
  const showing = Boolean(code && remote?.link && secondsLeft > 0)
  const anywhereOff = remote ? !remote.enabled : true

  return (
    <section aria-label={`Pair your phone with ${m.name}`} data-pair-phone-there className="grid min-w-0 gap-3 rounded-[10px] border border-border bg-panel px-5 py-4">
      <div className="grid gap-0.5">
        <h2 className="text-[15px] font-semibold text-fg">Pair your phone with {m.name} too</h2>
        <p className="text-[12.5px] text-fg-muted">
          To follow {m.name}&apos;s agents from your phone while this computer sleeps. The code comes from {m.name} through the link; the phone connects to it directly, end-to-end encrypted.
        </p>
      </div>
      {joined && !showing && (
        <p role="status" className="text-[13px] text-ok" data-pair-phone-joined>✓ {joined} is paired with {m.name}.</p>
      )}
      {showing ? (
        <CodeView remote={remote} code={code} secondsLeft={secondsLeft} onNew={() => void showCode()} onCancel={() => void cancel()} busy={busy} />
      ) : anywhereOff ? (
        <p className="text-[12.5px] text-fg-faint" data-pair-phone-off>Access from anywhere is off on {m.name}, so a phone could not reach it. Turn it on there.</p>
      ) : (
        <div className="grid gap-2">
          <button type="button" onClick={() => void showCode()} disabled={busy} className={BUTTON} data-pair-phone-show>
            {busy ? 'One moment…' : s.devices.length ? `Connect another phone to ${m.name}` : `Connect a phone to ${m.name}`}
          </button>
          <label className="flex w-fit cursor-pointer items-center gap-2 text-[13px] text-fg-muted">
            <input type="checkbox" className="h-4 w-4 accent-[var(--color-accent)]" checked={allowType} onChange={(e) => setAllowType(e.target.checked)} data-pair-phone-control />
            {allowType ? 'It can control sessions there: type, start agents, approve, stop' : 'View only: it can read, not type'}
          </label>
        </div>
      )}
      {error && <p role="alert" className="text-[12.5px] text-danger">{error}</p>}
      <PhonesList devices={s.devices} name={m.name} now={now} />
    </section>
  )
}

function PhonesList({ devices, name, now }: { devices: PairedDevice[]; name: string; now: number }) {
  if (devices.length === 0) return <p className="text-[12px] text-fg-faint" data-pair-phone-none>No phone is paired with {name} yet.</p>
  return (
    <div className="grid gap-1">
      <div className="text-[12px] text-fg-faint">Phones paired with {name}</div>
      <ul className="grid gap-1" data-pair-phone-list>
        {devices.map((d) => (
          <li key={d.id} className="flex min-w-0 flex-wrap items-center gap-x-2 text-[13px]" data-pair-phone={d.id}>
            <span className="min-w-0 truncate text-fg">{d.name}</span>
            <span className="text-[12px] text-fg-muted">{d.role === 'controller' ? 'can control' : 'view only'}</span>
            <span className="text-[12px] text-fg-faint">· seen {fmtAgo(d.last_seen, now)}</span>
          </li>
        ))}
      </ul>
      <p className="text-[11.5px] text-fg-faint">Removed, or given control, on {name}&apos;s own Settings → Devices → Use on your phone.</p>
    </div>
  )
}
