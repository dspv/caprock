/**
 * *2nd Brain in Obsidian* (ADR-117): a copy of 2nd Brain written as
 * Markdown into a vault, or a folder the user picks — one file per memory,
 * topics and projects as index notes. Export, not sync: Caprock writes only
 * into its own subfolder, rewrites only files it wrote and nobody changed,
 * and never reads the copy back in. Off for every folder until switched on.
 * Nothing leaves the machine.
 */
import { useCallback, useEffect, useState } from 'react'
import { api, errText, type BrainCopy, type BrainCopyKept, type BrainVault } from '@/lib/api'
import { fmtAgo } from '@/lib/format'
import { Section } from '@/components/SettingsParts'

const btn = 'shrink-0 rounded-[6px] border border-border px-3 py-1 text-[13px] text-fg hover:text-accent disabled:opacity-50 disabled:hover:text-fg'

/** One line on what a write or a removal did. */
export function copyOutcome(r: { written?: number; removed: number; kept: BrainCopyKept[] }): string {
  const parts: string[] = []
  if (r.written !== undefined) parts.push(`${r.written} written`)
  parts.push(`${r.removed} removed`)
  if (r.kept.length) parts.push(`${r.kept.length} left alone`)
  return parts.join(', ')
}

function Kept({ kept }: { kept: BrainCopyKept[] }) {
  if (!kept.length) return null
  return (
    <details className="text-[12.5px] text-fg-muted" data-copy-kept>
      <summary className="cursor-pointer">{kept.length} {kept.length === 1 ? 'file' : 'files'} left alone</summary>
      <ul className="mt-1 grid gap-0.5">
        {kept.map((k) => (
          <li key={k.path} className="mono break-all">
            {k.path} — {k.why === 'edited' ? 'you edited it' : 'not written by Caprock'}
          </li>
        ))}
      </ul>
    </details>
  )
}

function Row({ name, dir, copy, busy, act }: {
  name: string; dir: string; copy?: BrainCopy; busy: boolean
  act: (fn: () => Promise<string | void>) => void
}) {
  const [confirm, setConfirm] = useState(false)
  const on = copy?.on ?? false
  return (
    <li className="grid min-w-0 gap-1.5 rounded-[var(--radius-panel)] border border-border p-3" data-copy-row>
      <div className="min-w-0">
        <span className="block truncate text-[14px] font-medium text-fg">{name}</span>
        <span className="mono block break-all text-[11.5px] text-fg-muted">{dir}</span>
      </div>
      <label className="flex items-center gap-2 text-[13px] text-fg">
        <input type="checkbox" role="switch" aria-label={`Keep a copy of 2nd Brain in ${name}`} checked={on} disabled={busy}
          className="h-4 w-4 accent-[var(--color-accent)]"
          onChange={(e) => {
            const v = e.target.checked
            act(async () => {
              if (copy) { const r = await api.patchBrainCopy(copy.id, { on: v }); return r.result ? copyOutcome(r.result) : undefined }
              else if (v) { const r = await api.addBrainCopy(dir); return copyOutcome(r.result) }
            })
          }} />
        Keep a copy of 2nd Brain here
      </label>
      {copy && (
        <>
          <p className="text-[12.5px] text-fg-muted">
            Into <span className="mono">{copy.subfolder}/</span> · {copy.memories} {copy.memories === 1 ? 'memory' : 'memories'} · {copy.written_at ? `written ${fmtAgo(copy.written_at)}` : 'not written yet'}{!copy.on && ' · paused'}
          </p>
          {copy.error && <p role="status" className="text-[12.5px] text-danger [overflow-wrap:anywhere]">{copy.error}</p>}
          <label className="flex items-center gap-2 text-[12.5px] text-fg">
            <input type="checkbox" aria-label={`Include Personal folders in ${name}`} checked={copy.personal} disabled={busy}
              onChange={(e) => { const v = e.target.checked; act(() => api.patchBrainCopy(copy.id, { personal: v }).then(() => undefined)) }} />
            Include memories from folders labelled Personal
          </label>
          <Kept kept={copy.kept} />
          <div className="flex flex-wrap items-center gap-2">
            <button type="button" className={btn} disabled={busy} onClick={() => act(async () => copyOutcome((await api.writeBrainCopy(copy.id)).result))}>Write now</button>
            {confirm ? (
              <>
                <span className="text-[12.5px] text-fg-muted">Delete the files Caprock wrote in {copy.subfolder}/? Files you edited or added stay.</span>
                <button type="button" className={btn} disabled={busy} onClick={() => act(async () => { const r = await api.removeBrainCopy(copy.id); setConfirm(false); return copyOutcome(r) })}>Remove copy</button>
                <button type="button" className={btn} disabled={busy} onClick={() => setConfirm(false)}>Keep</button>
              </>
            ) : (
              <button type="button" className={btn} disabled={busy} onClick={() => setConfirm(true)}>Remove copy…</button>
            )}
          </div>
        </>
      )}
    </li>
  )
}

export function BrainObsidianCopy() {
  const [vaults, setVaults] = useState<BrainVault[]>([])
  const [copies, setCopies] = useState<BrainCopy[]>([])
  const [draft, setDraft] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [note, setNote] = useState('')
  const load = useCallback(() => {
    void Promise.all([api.brainVaults(), api.brainCopies()]).then(([v, c]) => { setVaults(v.vaults); setCopies(c.copies) }, (e: unknown) => setErr(errText(e)))
  }, [])
  useEffect(load, [load])
  const act = (fn: () => Promise<string | void>) => {
    setBusy(true); setErr(''); setNote('')
    fn().then((msg) => { if (msg) setNote(msg) }, (e: unknown) => setErr(errText(e))).finally(() => { setBusy(false); load() })
  }
  const byDir = new Map(copies.map((c) => [c.dir, c]))
  const vaultDirs = new Set(vaults.map((v) => v.path))
  const others = copies.filter((c) => !vaultDirs.has(c.dir))
  const add = () => {
    const p = draft.trim()
    if (!p) return
    act(async () => { const r = await api.addBrainCopy(p); setDraft(''); return copyOutcome(r.result) })
  }
  return (
    <Section title="2nd Brain in Obsidian">
      <p className="text-[12.5px] leading-relaxed text-fg-muted" data-keep>
        Caprock writes 2nd Brain into one folder of its own in the vault — a Markdown file per memory, with topics and projects as linked notes — and keeps it up to date a few minutes after it changes. It never touches a note outside that folder, leaves a file you edited as you made it, and never reads the copy back in. Memories from folders labelled Personal stay out unless you include them. Nothing leaves this computer.
      </p>
      {(vaults.length > 0 || others.length > 0) && (
        <ul aria-label="Copies of 2nd Brain" className="grid gap-2">
          {vaults.map((v) => <Row key={`v${v.id}`} name={v.name} dir={v.path} copy={byDir.get(v.path)} busy={busy} act={act} />)}
          {others.map((c) => <Row key={`c${c.id}`} name={c.dir.split(/[\\/]/).filter(Boolean).pop() ?? c.dir} dir={c.dir} copy={c} busy={busy} act={act} />)}
        </ul>
      )}
      <div className="grid min-w-0 gap-1.5">
        <span className="text-[13px] text-fg">{vaults.length ? 'Another folder' : 'Vault folder'}</span>
        <div className="flex min-w-0 gap-2">
          <input type="text" size={1} value={draft} spellCheck={false} placeholder="/Users/you/Documents/Vault" aria-label="Folder for a copy of 2nd Brain"
            className="mono min-w-0 flex-1 rounded-[6px] border border-border bg-panel px-2 py-1 text-[12.5px] text-fg placeholder:text-fg-faint"
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); add() } }} />
          <button type="button" className={btn} disabled={busy || !draft.trim()} onClick={add}>Keep a copy here</button>
        </div>
      </div>
      {note && <p role="status" className="text-[12.5px] text-fg-muted">{note}</p>}
      {err && <p role="alert" className="text-[12.5px] text-danger [overflow-wrap:anywhere]">{err}</p>}
    </Section>
  )
}
