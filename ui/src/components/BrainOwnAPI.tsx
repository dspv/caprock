/**
 * 2nd Brain read by the user's own API (ADR-138): an OpenAI-compatible
 * address, a model there and a key, for someone who would rather not spend a
 * coding plan's quota on it. One Save for the three, then a check that asks
 * that address for one word, so a wrong key is said here and not when a
 * session ends. The line above the button names where sessions will go before
 * anything is saved (rule 4). The key is write-only, and the daemon drops it
 * when the address moves to another host.
 */
import { useState } from 'react'
import { api, errText, type BrainAutoStatus } from '@/lib/api'
import { brainDisclosure } from '@/lib/brain'
import { SecretInput, SecretPill, whereText } from './SecretField'

/** The host of an address as it is typed; '' until it is one. */
export function typedHost(address: string): string {
  try {
    const u = new URL(address.trim())
    return u.protocol === 'https:' || u.protocol === 'http:' ? u.host : ''
  } catch {
    return ''
  }
}

function isLocal(host: string): boolean {
  return /^(localhost|127(\.\d+){3}|\[::1\])(:\d+)?$/i.test(host)
}

const input = 'mono min-w-0 flex-1 rounded-[6px] border border-border bg-panel px-2 py-1 text-[12.5px] text-fg placeholder:text-fg-faint'
const plain = 'rounded-[6px] border border-border px-3 py-1.5 text-[13px] text-fg hover:text-accent disabled:opacity-50 disabled:hover:text-fg'

export function BrainOwnAPI({ own, chosen, reload, onRemoved }: {
  own: NonNullable<BrainAutoStatus['api']>
  /** Reads go through it now; else Save also chooses it. */
  chosen: boolean
  reload: () => void
  onRemoved: () => void
}) {
  const [url, setUrl] = useState(own.url)
  const [model, setModel] = useState(own.model)
  const [key, setKey] = useState('')
  const [busy, setBusy] = useState('')
  const [said, setSaid] = useState<{ ok: boolean; text: string } | null>(null)
  const host = typedHost(url)
  // The key kept is for the host kept: another host asks for its own.
  const kept = own.key_set && host === own.host
  const changed = !chosen || url.trim() !== own.url || model.trim() !== own.model || key.trim() !== ''

  const check = async () => {
    setBusy('check')
    const r = await api.brainAPICheck()
    setSaid(r.ok ? { ok: true, text: 'It answered.' } : { ok: false, text: r.error ?? 'It did not answer.' })
  }
  const act = async (f: () => Promise<void>) => {
    setSaid(null)
    try {
      await f()
    } catch (e) {
      setSaid({ ok: false, text: errText(e) })
    } finally {
      setBusy('')
    }
  }
  const save = () => act(async () => {
    setBusy('save')
    const st = await api.brainSettings({
      reader: 'api',
      api: { url: url.trim(), ...(key.trim() ? { key: key.trim() } : {}) },
      models: { api: model.trim() },
    })
    setKey('')
    // As the daemon keeps it: no trailing slash, the endpoint cut to its base.
    if (st?.api) setUrl(st.api.url)
    setModel(model.trim())
    reload()
    await check()
  })
  const remove = () => act(async () => {
    setBusy('remove')
    await api.brainSettings({ ...(chosen ? { reader: 'auto' as const } : {}), api: { url: '' }, models: { api: '' } })
    setUrl('')
    setModel('')
    setKey('')
    reload()
    onRemoved()
  })

  return (
    <div className="grid gap-2 rounded-[8px] border border-border p-3" data-brain-own-api>
      <label className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1 text-[13px]">
        <span className="w-28 shrink-0 text-fg">Address</span>
        <input type="text" size={1} value={url} placeholder="https://api.deepseek.com" aria-label="API address" spellCheck={false} autoCapitalize="off" autoCorrect="off" className={input} onChange={(e) => setUrl(e.target.value)} />
      </label>
      <label className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1 text-[13px]">
        <span className="w-28 shrink-0 text-fg">Model</span>
        <input type="text" size={1} value={model} placeholder="as the provider names it" aria-label="API model" spellCheck={false} autoCapitalize="off" autoCorrect="off" className={input} onChange={(e) => setModel(e.target.value)} />
      </label>
      <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1 text-[13px]">
        <span className="w-28 shrink-0 text-fg">API key</span>
        {kept && <SecretPill where={own.key_where} />}
        <SecretInput value={key} onChange={setKey} label="API key" placeholder={kept ? 'Paste a new one to replace it' : 'None for a server of your own'} />
      </div>
      <p className="text-[12.5px] leading-relaxed text-fg-muted" data-keep data-brain-own-api-sends>
        {/* Once it reads, the line under the switch says the same. */}
        {!host
          ? 'Any OpenAI-compatible API: DeepSeek, OpenRouter, or a server on this computer. '
          : chosen && host === own.host ? '' : `${brainDisclosure('api', { host, local: isLocal(host) })} `}
        {whereText(kept ? own.key_where : undefined)}.
      </p>
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          className="rounded-[6px] bg-accent px-3 py-1.5 text-[13px] font-medium text-panel disabled:opacity-50"
          disabled={!!busy || !host || !model.trim() || !changed}
          onClick={() => void save()}
        >
          {busy === 'save' ? 'Saving…' : chosen ? 'Save' : 'Save and read with it'}
        </button>
        {own.url && own.model && (
          <button type="button" className={plain} disabled={!!busy} onClick={() => void act(check)}>{busy === 'check' ? 'Checking…' : 'Check'}</button>
        )}
        {own.url && (
          <button type="button" className={plain} disabled={!!busy} title={chosen ? 'Deletes the address and key here; reads go back to Auto' : 'Deletes the address and key here'} onClick={() => void remove()}>
            {busy === 'remove' ? 'Removing…' : 'Remove'}
          </button>
        )}
        {said && <span role="status" className={`min-w-0 text-[12.5px] [overflow-wrap:anywhere] ${said.ok ? 'text-ok' : 'text-danger'}`}>{said.text}</span>}
      </div>
    </div>
  )
}
