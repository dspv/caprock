/**
 * Import Limitless or Bee (ADR-128, amended 2026-12-18): the text export of a
 * wearable, a file the user picks, read on this computer. Titles and
 * summaries become memories in a project of their own, under the rules Omi's
 * have; what was said is not imported. The same file again adds only what is
 * new. *Remove…* takes one source's memories out; the file is never touched.
 */
import { useEffect, useRef, useState } from 'react'
import { api, errText, type BrainImportResult, type ImportSource } from '@/lib/api'
import { IMPORT_LABEL } from '@/lib/brain'
import { Sheet, SheetButton } from '@/components/Sheet'

const SOURCES: ImportSource[] = ['limitless', 'bee']

/** "Limitless: 12 new, 3 already here, 40 skipped as too short or repeated". */
export function importLine(r: BrainImportResult): string {
  return SOURCES.flatMap((s) => {
    const c = r.sources[s]
    if (!c) return []
    const parts = [
      `${c.added.toLocaleString()} new`,
      c.updated && `${c.updated.toLocaleString()} updated`,
      c.unchanged && `${c.unchanged.toLocaleString()} already here`,
      c.deleted && `${c.deleted.toLocaleString()} you deleted earlier left out`,
      c.skipped && `${c.skipped.toLocaleString()} skipped as too short or repeated`,
    ].filter(Boolean)
    return [`${IMPORT_LABEL[s]}: ${parts.join(', ')}`]
  }).join('. ')
}

export function WearableImport({ onClose }: { onClose: () => void }) {
  const input = useRef<HTMLInputElement>(null)
  const [held, setHeld] = useState<Partial<Record<ImportSource, number>>>({})
  const [busy, setBusy] = useState(false)
  const [note, setNote] = useState('')
  const [error, setError] = useState('')
  const [confirm, setConfirm] = useState<ImportSource | undefined>()
  const act = async (fn: () => Promise<string>) => {
    setBusy(true)
    setNote('')
    setError('')
    try {
      setNote(await fn())
      setHeld((await api.brainImports()).memories)
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }
  useEffect(() => { api.brainImports().then((r) => setHeld(r.memories), () => { /* nothing to list */ }) }, [])
  const pick = (file: File | undefined) => {
    if (file) void act(async () => importLine(await api.importWearable(file)))
    if (input.current) input.current.value = ''
  }
  return (
    <Sheet title="Import Limitless or Bee" label="Import Limitless or Bee" width={560} onClose={onClose} footer={<SheetButton onClick={onClose}>Done</SheetButton>}>
      <div className="grid gap-3 px-5 py-4 text-[13px] leading-relaxed text-fg-muted" data-wearable-import>
        <p>
          <span className="text-fg">Limitless:</span> the .zip of your data export, or one lifelog (.md) from it.{' '}
          <span className="text-fg">Bee:</span> run <span className="mono">bee sync</span>, then compress the <span className="mono">bee-sync</span> folder it makes.
        </p>
        <p>
          Read on this computer; nothing is sent. Titles, summaries and the facts you confirmed in Bee become memories in their own project,
          never added to a coding session by themselves; your agents find them when they search. What was said is not imported, so keep the file.
        </p>
        <div>
          <SheetButton primary disabled={busy} onClick={() => input.current?.click()}>{busy ? 'Working…' : 'Choose the file…'}</SheetButton>
          <input ref={input} type="file" accept=".zip,.md,.txt,application/zip,text/markdown,text/plain" aria-label="Limitless or Bee export" className="hidden"
            onChange={(e) => pick(e.target.files?.[0])} />
        </div>
        {note && <p role="status" className="text-fg" data-import-note>{note}</p>}
        {error && <p role="alert" className="text-danger [overflow-wrap:anywhere]">{error}</p>}
        {SOURCES.filter((s) => (held[s] ?? 0) > 0).map((s) => (
          <div key={s} className="flex flex-wrap items-center gap-2 border-t border-border pt-2" data-import-source={s}>
            <span className="text-fg">{IMPORT_LABEL[s]}: {held[s]!.toLocaleString()} {held[s] === 1 ? 'memory' : 'memories'}</span>
            {confirm === s ? <>
              <SheetButton disabled={busy} onClick={() => { setConfirm(undefined); void act(async () => `${(await api.removeBrainImport(s)).removed.toLocaleString()} removed.`) }}>Remove them</SheetButton>
              <SheetButton disabled={busy} onClick={() => setConfirm(undefined)}>Keep</SheetButton>
            </> : <SheetButton disabled={busy} onClick={() => setConfirm(s)}>Remove…</SheetButton>}
          </div>
        ))}
      </div>
    </Sheet>
  )
}
