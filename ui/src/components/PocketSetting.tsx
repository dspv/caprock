/**
 * Settings → Apps & alerts → Pocket (ADR-128, amended 2026-12-19): the user's
 * Pocket recordings in 2nd Brain, as their titles and summaries.
 *
 * Pocket documents one way in for an app like Caprock: an API key the user
 * makes in the Pocket app (Settings → Developer → API Keys), sent as a Bearer
 * header to public.heypocketai.com. So the section is the key field Omi's
 * *Paste a key instead* is, kept like every other credential (SecretField),
 * checked by Pocket with one small read before it is kept. Off until
 * connected; read-only toward Pocket.
 *
 * Rule 4 / ADR-047: the section says, before and after connecting, where
 * Caprock calls (public.heypocketai.com) and what it sends — the key and which
 * page of recordings to read — that a transcript is never asked for, and that
 * nothing goes back to Pocket. Connected, it says how the recordings were
 * sorted and that they live apart, in the project Pocket, as Omi's do.
 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errText, type PocketStatus } from '@/lib/api'
import { fmtAgo } from '@/lib/format'
import { Section } from './SettingsParts'
import { SecretField, SecretPill, type SecretProvider } from './SecretField'
import { OMI_SKIP_LABEL } from './OmiSetting'

const BUTTON = 'h-[34px] rounded-[7px] border border-border-strong px-3 text-[13px] text-fg hover:bg-panel-2 disabled:opacity-50'

const PROVIDER: SecretProvider = {
  name: 'Pocket',
  host: 'public.heypocketai.com',
  sentWhen: 'when Caprock reads your Pocket, every 30 minutes and on Read now.',
  revokeAt: 'the Pocket app (Settings → Developer → API Keys)',
  revokeHow: 'delete the key there.',
}

/** A Pocket API key's shape (internal/pocket keyPattern): checked before anything is sent. */
export const POCKET_KEY = /^pk_[A-Za-z0-9._~+/=-]{8,500}$/

/** What goes where, said on the screen (ADR-047). */
export const POCKET_SENDS =
  'Caprock reads the titles and summaries of your Pocket recordings from public.heypocketai.com every 30 minutes and keeps them in 2nd Brain on this computer, where your agents find them. ' +
  'It sends Pocket only your key and which recordings to read, never asks for a transcript, never writes to Pocket, and does not copy them to your other computers or the cloud backup.'

/** The skipped count by reason, for the line's tooltip. */
function skippedTitle(st: Pick<PocketStatus, 'skipped_by'>): string | undefined {
  const parts = Object.entries(st.skipped_by ?? {})
    .filter(([, n]) => (n ?? 0) > 0)
    .map(([k, n]) => `${(n ?? 0).toLocaleString()} ${OMI_SKIP_LABEL[k as keyof typeof OMI_SKIP_LABEL] ?? k}`)
  return parts.length ? `Skipped: ${parts.join(' · ')}` : undefined
}

export function PocketSetting() {
  const [st, setSt] = useState<PocketStatus | null>(null)
  const [error, setError] = useState('')
  const [replacing, setReplacing] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const alive = useRef(true)

  const load = useCallback(async () => {
    try {
      const s = await api.pocket()
      if (alive.current) setSt(s)
      return s
    } catch (e) {
      if (alive.current) setError(errText(e))
      return null
    }
  }, [])

  useEffect(() => {
    alive.current = true
    void load()
    return () => { alive.current = false }
  }, [load])

  // While a read runs, or right after connecting before the first one ends,
  // follow it so the count moves by itself.
  const following = !!st?.connected && (!!st.reading || !st.last_read_at)
  useEffect(() => {
    if (!following) return
    const t = window.setInterval(() => { void load() }, 2500)
    return () => window.clearInterval(t)
  }, [following, load])

  const readNow = async () => {
    setError('')
    try {
      await api.pocketRead()
      setSt((s) => (s ? { ...s, reading: true } : s))
    } catch (e) {
      setError(errText(e))
    }
  }

  const disconnect = async (memories: boolean) => {
    setError('')
    setBusy(true)
    try {
      await api.pocketDisconnect(memories)
      setConfirm(false)
      setReplacing(false)
      await load()
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const connected = !!st?.connected
  const status = connected ? (st?.key_refused ? 'Needs you' : 'Connected') : 'Off'
  const keyField = (
    <div className="grid gap-1.5">
      <p className="text-[13px] text-fg-muted">
        In the Pocket app: Settings → Developer → API Keys → create a key with read access, then copy it here. It starts with <span className="mono">pk_</span>.
      </p>
      <SecretField
        label="Pocket API key"
        what="Pocket key"
        set={false}
        provider={PROVIDER}
        placeholder="pk_…"
        saveLabel="Connect"
        busyLabel="Checking…"
        onSave={async (key) => {
          if (!POCKET_KEY.test(key.trim().replace(/^Bearer\s+/, ''))) throw new Error('That is not a Pocket API key: it starts with pk_.')
          setSt(await api.pocketKey(key))
          setReplacing(false)
          setError('')
        }}
        footer={replacing ? <button type="button" className="text-[12.5px] text-fg-muted hover:text-fg" onClick={() => setReplacing(false)}>Cancel</button> : undefined}
      />
    </div>
  )

  return (
    <Section title="Pocket" aside={st && <span data-pocket-status className={`text-[13px] ${connected && !st.key_refused ? 'text-ok' : st?.key_refused ? 'text-warn' : 'text-fg-muted'}`}>{status}</span>}>
      <p className="text-[14px] text-fg-muted">
        Bring the summaries of what your Pocket recorder heard into Caprock, so your agents know them too.
      </p>

      {!connected && st && keyField}

      {connected && st && (
        <div className="grid gap-2" data-pocket-connected>
          <p className="text-[15px] text-fg" data-keep>
            <span data-pocket-count>{st.memories.toLocaleString()} {st.memories === 1 ? 'recording' : 'recordings'}</span> from Pocket in 2nd Brain
            <span className="text-fg-muted">
              {' · '}
              {st.reading ? 'reading now…' : st.last_ok_at ? `last read ${fmtAgo(st.last_ok_at)}` : 'first read starting…'}
            </span>
          </p>
          {st.read > 0 && (
            <p className="text-[13px] text-fg-muted" data-keep data-pocket-sorted title={skippedTitle(st)}>
              {st.read.toLocaleString()} read · {st.skipped.toLocaleString()} skipped as noise
            </p>
          )}
          <p className="text-[13px] text-fg-muted" data-help>
            Kept apart in the project <span className="text-fg">{st.project || 'Pocket'}</span>: never added to a coding session by itself; your agents find them when they search 2nd Brain.
          </p>
          <div className="flex flex-wrap items-center gap-2"><SecretPill hint={st.hint} where={st.where} /></div>
          {st.last_error && <p role="status" data-keep className="text-[13px] text-warn [overflow-wrap:anywhere]">{st.last_error}</p>}
          {(st.key_refused || replacing) && keyField}
          <div className="flex flex-wrap items-center gap-2">
            {!st.key_refused && (
              <button type="button" className={BUTTON} disabled={!!st.reading} onClick={() => void readNow()} data-pocket-read>Read now</button>
            )}
            {!st.key_refused && !replacing && (
              <button type="button" className={BUTTON} disabled={busy} onClick={() => setReplacing(true)} data-pocket-replace>Paste a new key</button>
            )}
            {!confirm && <button type="button" className={BUTTON} disabled={busy} onClick={() => setConfirm(true)} data-pocket-disconnect>Disconnect</button>}
          </div>
          {confirm && (
            <div className="grid gap-2 rounded-[10px] border border-border-strong p-3" data-pocket-confirm>
              <p className="text-[14px] text-fg">Stop reading Pocket and delete the stored key. Keep the {st.memories.toLocaleString()} Pocket {st.memories === 1 ? 'recording' : 'recordings'} already in 2nd Brain?</p>
              <div className="flex flex-wrap gap-2">
                <button type="button" className={BUTTON} disabled={busy} onClick={() => void disconnect(false)} data-pocket-keep>Disconnect, keep them</button>
                <button type="button" className={`${BUTTON} text-danger`} disabled={busy} onClick={() => void disconnect(true)} data-pocket-remove>Disconnect and remove them</button>
                <button type="button" className="text-[13px] text-fg-muted hover:text-fg" onClick={() => setConfirm(false)}>Cancel</button>
              </div>
              <p className="text-[12.5px] text-fg-muted">To take Caprock’s access back at Pocket too, delete the key in the Pocket app.</p>
            </div>
          )}
        </div>
      )}

      <p className="text-[12.5px] leading-snug text-fg-muted" data-keep data-pocket-sends>{POCKET_SENDS}</p>
      {error && <p role="alert" className="text-[13px] text-danger [overflow-wrap:anywhere]">{error}</p>}
    </Section>
  )
}
