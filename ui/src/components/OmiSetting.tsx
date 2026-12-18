/**
 * Settings → Apps & alerts → Omi (ADR-128): the user's Omi memories in 2nd Brain.
 *
 * One button: **Connect Omi** opens Omi's own consent page in the browser
 * (OAuth with PKCE, redirected back to this daemon on loopback); once the
 * user approves, the section says Connected and the first read starts at
 * once. "Paste a key instead" is the small way round for when the sign-in
 * does not work: an Omi MCP key from the Omi app, kept like every other
 * credential (SecretField). Off until connected; read-only toward Omi.
 *
 * Rule 4 / ADR-047: the section says, before and after connecting, where
 * Caprock calls (api.omi.me) and what it sends — only the sign-in and which
 * page of memories to read — and that nothing goes back to Omi.
 *
 * Connected, it also says how the memories were sorted (ADR-128, amended
 * 2026-12-16): how many were read and how many skipped as noise (the
 * reasons in the line's tooltip), and that they live apart, in the project
 * Omi, never added to a coding session by themselves.
 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errText, type OmiSkipReason, type OmiStatus } from '@/lib/api'
import { fmtAgo } from '@/lib/format'
import { openExternal } from '@/lib/nudges'
import { extTitle } from '@/lib/externalLinks'
import { Section } from './SettingsParts'
import { SecretField, SecretPill, type SecretProvider } from './SecretField'

const PRIMARY = 'h-11 justify-self-start rounded-[10px] bg-accent px-6 text-[15px] font-semibold text-panel hover:brightness-110 disabled:opacity-50'
const BUTTON = 'h-[34px] rounded-[7px] border border-border-strong px-3 text-[13px] text-fg hover:bg-panel-2 disabled:opacity-50'
const LINK = 'justify-self-start text-[12.5px] text-fg-muted underline decoration-dotted underline-offset-2 hover:text-fg'

const PROVIDER: SecretProvider = {
  name: 'Omi',
  host: 'api.omi.me',
  sentWhen: 'when Caprock reads your memories, every 30 minutes and on Read now.',
  revokeAt: 'the Omi app (Settings → Developer Settings → MCP Server → API Keys)',
  revokeHow: 'delete the key there.',
}

/** An Omi MCP key's shape (internal/omi keyPattern): checked before anything is sent. */
export const OMI_KEY = /^omi_mcp_[0-9a-f]{32}$/

/** What goes where, said on the screen (ADR-047). */
export const OMI_SENDS =
  'Caprock reads your Omi memories from api.omi.me every 30 minutes and keeps them in 2nd Brain on this computer, where your agents find them. ' +
  'It sends Omi only your sign-in and which page of memories to read, never writes to Omi, and does not copy them to your other computers or the cloud backup.'

/** Each skip reason as the screen names it (store.OmiSkip*, docs/omi.md). */
export const OMI_SKIP_LABEL: Record<OmiSkipReason, string> = {
  short: 'too short',
  duplicate: 'said twice',
  activity: 'screen activity',
  removed: 'removed in Omi',
  outdated: 'no longer true',
  locked: 'cut short by Omi',
}

/** The skipped count by reason, for the line's tooltip. */
function skippedTitle(st: Pick<OmiStatus, 'skipped_by'>): string | undefined {
  const parts = (Object.keys(OMI_SKIP_LABEL) as OmiSkipReason[])
    .filter((k) => (st.skipped_by?.[k] ?? 0) > 0)
    .map((k) => `${(st.skipped_by?.[k] ?? 0).toLocaleString()} ${OMI_SKIP_LABEL[k]}`)
  return parts.length ? `Skipped: ${parts.join(' · ')}` : undefined
}

export function OmiSetting() {
  const [st, setSt] = useState<OmiStatus | null>(null)
  const [error, setError] = useState('')
  const [flow, setFlow] = useState<{ id: string; url: string } | null>(null)
  const [pasting, setPasting] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const alive = useRef(true)

  const load = useCallback(async () => {
    try {
      const s = await api.omi()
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

  // While a sign-in waits for the browser, ask how it is going.
  useEffect(() => {
    if (!flow) return
    const t = window.setInterval(async () => {
      try {
        const f = await api.omiFlow(flow.id)
        if (f.status === 'pending') return
        setFlow(null)
        if (f.status === 'ok') {
          setError('')
          void load()
        } else {
          setError(f.error ?? 'Omi did not connect.')
        }
      } catch { /* the daemon restarted: keep asking */ }
    }, 1500)
    return () => window.clearInterval(t)
  }, [flow, load])

  // While a read runs, or right after connecting before the first one ends,
  // follow it so the count moves by itself.
  const following = !!st?.connected && (!!st.reading || !st.last_read_at)
  useEffect(() => {
    if (!following) return
    const t = window.setInterval(() => { void load() }, 2500)
    return () => window.clearInterval(t)
  }, [following, load])

  const connect = async () => {
    setError('')
    setBusy(true)
    try {
      const r = await api.omiStart()
      setFlow({ id: r.flow, url: r.auth_url })
      openExternal(r.auth_url)
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const readNow = async () => {
    setError('')
    try {
      await api.omiRead()
      setSt((s) => (s ? { ...s, reading: true } : s))
    } catch (e) {
      setError(errText(e))
    }
  }

  const disconnect = async (memories: boolean) => {
    setError('')
    setBusy(true)
    try {
      await api.omiDisconnect(memories)
      setConfirm(false)
      setPasting(false)
      await load()
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const connected = !!st?.connected
  const status = connected ? (st?.sign_in_again ? 'Needs you' : 'Connected') : 'Off'

  return (
    <Section title="Omi" aside={st && <span data-omi-status className={`text-[13px] ${connected && !st.sign_in_again ? 'text-ok' : st?.sign_in_again ? 'text-warn' : 'text-fg-muted'}`}>{status}</span>}>
      <p className="text-[14px] text-fg-muted">
        Bring what your Omi wearable or app remembers about you into 2nd Brain, so your agents know it too.
      </p>

      {!connected && (
        <>
          {flow ? (
            <p className="text-[14px] text-fg" data-omi-waiting>
              Approve Caprock on Omi’s page in your browser; this section says Connected by itself.{' '}
              <a href={flow.url} target="_blank" rel="noreferrer" title={extTitle()} onClick={(e) => { e.preventDefault(); openExternal(flow.url) }} className="link">Open the page again</a>
              {' · '}
              <button type="button" className="link" onClick={() => setFlow(null)}>Cancel</button>
            </p>
          ) : (
            <button type="button" data-omi-connect className={PRIMARY} disabled={busy || !st} onClick={() => void connect()}>
              Connect Omi
            </button>
          )}
          {!pasting && (
            <button type="button" data-omi-paste className={LINK} onClick={() => setPasting(true)}>
              Sign-in not working? Paste a key instead
            </button>
          )}
          {pasting && (
            <div className="grid gap-1.5">
              <p className="text-[13px] text-fg-muted">
                In the Omi app: Settings → Developer Settings → MCP Server → API Keys → create a key, then copy it here. It starts with <span className="mono">omi_mcp_</span>.
              </p>
              <SecretField
                label="Omi MCP key"
                what="Omi key"
                set={false}
                provider={PROVIDER}
                placeholder="omi_mcp_…"
                saveLabel="Connect"
                busyLabel="Checking…"
                onSave={async (key) => {
                  if (!OMI_KEY.test(key.trim())) throw new Error('That is not an Omi MCP key: it starts with omi_mcp_ and has 32 more letters and digits.')
                  setSt(await api.omiKey(key))
                  setPasting(false)
                  setError('')
                }}
                footer={<button type="button" className="text-[12.5px] text-fg-muted hover:text-fg" onClick={() => setPasting(false)}>Cancel</button>}
              />
            </div>
          )}
        </>
      )}

      {connected && st && (
        <div className="grid gap-2" data-omi-connected>
          <p className="text-[15px] text-fg" data-keep>
            <span data-omi-count>{st.memories.toLocaleString()} {st.memories === 1 ? 'memory' : 'memories'}</span> from Omi in 2nd Brain
            <span className="text-fg-muted">
              {' · '}
              {st.reading ? 'reading now…' : st.last_ok_at ? `last read ${fmtAgo(st.last_ok_at)}` : 'first read starting…'}
            </span>
          </p>
          {st.read > 0 && (
            <p className="text-[13px] text-fg-muted" data-keep data-omi-sorted title={skippedTitle(st)}>
              {st.read.toLocaleString()} read · {st.skipped.toLocaleString()} skipped as noise
            </p>
          )}
          <p className="text-[13px] text-fg-muted" data-help>
            Kept apart in the project <span className="text-fg">{st.project || 'Omi'}</span>: never added to a coding session by itself; your agents find them when they search 2nd Brain.
          </p>
          {st.auth === 'key' && (
            <div className="flex flex-wrap items-center gap-2"><SecretPill hint={st.hint} where={st.where} /></div>
          )}
          {st.auth === 'oauth' && <p className="text-[13px] text-fg-muted" data-help>Signed in with Omi. The sign-in is kept in {st.where?.kind === 'file' ? 'a file only your user can read' : 'your macOS login keychain'}.</p>}
          {st.last_error && <p role="status" data-keep className="text-[13px] text-warn [overflow-wrap:anywhere]">{st.last_error}</p>}
          <div className="flex flex-wrap items-center gap-2">
            {st.sign_in_again ? (
              <button type="button" className={PRIMARY} disabled={busy} onClick={() => void connect()} data-omi-connect>Connect Omi again</button>
            ) : (
              <button type="button" className={BUTTON} disabled={!!st.reading} onClick={() => void readNow()} data-omi-read>Read now</button>
            )}
            {!confirm && <button type="button" className={BUTTON} disabled={busy} onClick={() => setConfirm(true)} data-omi-disconnect>Disconnect</button>}
          </div>
          {flow && <p className="text-[13px] text-fg-muted">Approve Caprock on Omi’s page in your browser.</p>}
          {confirm && (
            <div className="grid gap-2 rounded-[10px] border border-border-strong p-3" data-omi-confirm>
              <p className="text-[14px] text-fg">Stop reading Omi and delete the stored sign-in. Keep the {st.memories.toLocaleString()} Omi memories already in 2nd Brain?</p>
              <div className="flex flex-wrap gap-2">
                <button type="button" className={BUTTON} disabled={busy} onClick={() => void disconnect(false)} data-omi-keep>Disconnect, keep them</button>
                <button type="button" className={`${BUTTON} text-danger`} disabled={busy} onClick={() => void disconnect(true)} data-omi-remove>Disconnect and remove them</button>
                <button type="button" className="text-[13px] text-fg-muted hover:text-fg" onClick={() => setConfirm(false)}>Cancel</button>
              </div>
              <p className="text-[12.5px] text-fg-muted">To take Caprock’s access back at Omi too, remove it in the Omi app.</p>
            </div>
          )}
        </div>
      )}

      <p className="text-[12.5px] leading-snug text-fg-muted" data-keep data-omi-sends>{OMI_SENDS}</p>
      {error && <p role="alert" className="text-[13px] text-danger [overflow-wrap:anywhere]">{error}</p>}
    </Section>
  )
}
