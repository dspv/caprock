/**
 * The cockpit's model chip — *Opus 5.6 · high* — and, for a Claude Code or
 * Codex session Caprock started, the menu that changes both while it runs
 * (ADR-135): the agent's own /model, for this session only. Codex's models
 * are the ones its own files list, asked for when the menu opens.
 *
 * The same menu stands in the message field (`field`: the chat's, and the
 * composer's under a terminal), where other tools have it and a user looked
 * for it (owner, 2026-12-28). There it opens upwards, and is absent where
 * nothing can be changed: the panel names the model.
 *
 * A pick acts at once. What the agent warns of is said in the menu before
 * the pick: the next reply on another model re-reads the whole conversation.
 */
import { useEffect, useRef, useState } from 'react'
import { api, ApiError, errText } from '@/lib/api'
import { MODELS, modelFamily } from '@/lib/claudeModels'
import { EFFORT_SHORT, EFFORT_WORDS } from '@/lib/effort'
import { SESSION_EFFORTS, modelSwitchable, notePick, useShownModel, type ModelRow } from '@/lib/sessionModel'
import { useAgentCatalog } from './AgentPicker'
import { machinePageId } from '@/lib/machinepage'
import { useCanControl } from '@/lib/useCanControl'

const MENU_W = 264

/**
 * Why a switch did not happen. Another computer whose Caprock is from before
 * ADR-135 refuses the request as one of its own (403, or 404 from its router),
 * in words about Settings and pairing that say nothing of the reason.
 */
function switchRefusal(e: unknown): string {
  if (machinePageId() && e instanceof ApiError && (e.status === 404 || (e.status === 403 && /done on the machine/.test(errText(e))))) {
    return 'That computer runs an older Caprock that cannot change this yet: update Caprock there.'
  }
  return errText(e)
}

export function ModelChip({ s, className, field = false }: { s: ModelRow; className: string; field?: boolean }) {
  const canControl = useCanControl()
  const { model, effort } = useShownModel(s)
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [note, setNote] = useState('')
  const ref = useRef<HTMLSpanElement>(null)
  // Fixed under the chip, as the permission-mode menu is: the panel scrolls.
  const [at, setAt] = useState<{ left: number; top?: number; bottom?: number; maxHeight: string }>({ left: 0, maxHeight: '' })
  useEffect(() => {
    if (!open) return
    const close = (e: MouseEvent) => { if (!ref.current?.contains(e.target as Node)) setOpen(false) }
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false) }
    document.addEventListener('mousedown', close)
    document.addEventListener('keydown', esc)
    return () => {
      document.removeEventListener('mousedown', close)
      document.removeEventListener('keydown', esc)
    }
  }, [open])

  if (field && !modelSwitchable(s, canControl)) return null
  if (!model) {
    if (field) return null
    return effort ? <span data-hero-effort className={className} aria-label={`${effort} reasoning effort`}>{effort} effort</span> : null
  }
  const words = (
    <span className={field ? 'truncate font-medium text-fg' : 'font-semibold text-fg'}>{model}{effort ? <span data-hero-effort={field ? undefined : true} className="font-normal text-fg-muted" aria-label={`${effort} reasoning effort`}> · {effort}</span> : null}</span>
  )
  if (!modelSwitchable(s, canControl)) return <span data-hero-model className={className}>{words}</span>

  // The family now: from the name shown, which a pick changes before the row.
  const now = MODELS.map(([id]) => modelFamily(id)).find((f) => model.toLowerCase().startsWith(f)) ?? modelFamily(s.model)

  async function pick(p: { model?: string; effort?: string }) {
    setBusy(true)
    setNote('')
    try {
      notePick(s, await api.setSessionModel(s.session_id, p))
      setOpen(false)
    } catch (e) {
      setNote(switchRefusal(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <span ref={ref} className="inline-flex min-w-0">
      <button type="button" {...(field ? { 'data-field-model': true } : { 'data-hero-model': true })} aria-haspopup="menu" aria-expanded={open} disabled={busy && !open}
        aria-label={`Model: ${model}${effort ? `, ${effort} effort` : ''}. Change it`}
        // In the field, the words being typed keep the keyboard.
        onMouseDown={field ? (e) => e.preventDefault() : undefined}
        onClick={(e) => {
          const r = e.currentTarget.getBoundingClientRect()
          const width = Math.min(MENU_W, window.innerWidth - 32)
          const left = Math.max(16, Math.min(r.left, window.innerWidth - width - 16))
          setAt(field
            ? { left, bottom: window.innerHeight - r.top + 4, maxHeight: `${Math.max(160, Math.round(r.top) - 20)}px` }
            : { left, top: r.bottom + 4, maxHeight: `max(160px, calc(100vh - ${Math.round(r.bottom + 4)}px - 16px))` })
          setOpen((o) => !o)
          setNote('')
        }}
        className={`${className} cursor-pointer outline-none hover:bg-panel-2 focus-visible:ring-1 focus-visible:ring-accent`}>
        {words}
        <span aria-hidden className="text-[9px]">▾</span>
      </button>
      {open && (
        <span role="menu" aria-label="Model and effort" aria-busy={busy}
          style={at}
          className="fixed z-50 grid w-[min(264px,calc(100vw-32px))] content-start gap-0.5 overflow-y-auto whitespace-normal rounded-[10px] border border-border-strong bg-panel p-2 text-[13px] shadow-lg">
          {s.agent === 'codex'
            ? <CodexRows model={model} busy={busy} onPick={(id) => void pick({ model: id })} />
            : MODELS.map(([id, label]) => {
              const family = modelFamily(id)
              const [name, says] = label.split(' · ')
              const on = family === now
              return <Row key={id} id={family} name={on ? model : name!} says={says} on={on} busy={busy} onPick={() => void pick({ model: family })} />
            })}
          <span role="group" aria-label="Effort" className="mt-1 grid gap-1 border-t border-border px-1 pt-2">
            <span className="text-[11px] font-semibold uppercase tracking-[0.08em] text-fg-muted">Effort</span>
            <span className="flex h-[28px] gap-[2px] rounded-[7px] border border-border bg-panel-2 p-[2px] pointer-coarse:h-[36px]">
              {SESSION_EFFORTS.map((v) => (
                <button key={v} type="button" role="menuitemradio" aria-checked={v === effort} aria-label={`${EFFORT_WORDS[v]} effort`} disabled={busy || v === effort} data-effort={v}
                  onClick={() => void pick({ effort: v })}
                  className={`flex min-w-0 flex-1 items-center justify-center rounded-[5px] text-[12px] leading-none outline-none focus-visible:ring-1 focus-visible:ring-accent ${
                    v === effort ? 'bg-panel font-semibold text-fg shadow-[inset_0_0_0_1px_var(--color-border-strong)]' : 'text-fg-muted hover:text-fg disabled:opacity-50'}`}>
                  {EFFORT_SHORT[v]}
                </button>
              ))}
            </span>
          </span>
          <span role="status" className={`px-1 pt-1 text-[12px] leading-snug ${note ? 'text-warn' : 'text-fg-muted'}`}>
            {busy ? 'Switching…' : note || 'For this session only. On another model, the next reply re-reads the whole conversation.'}
          </span>
        </span>
      )}
    </span>
  )
}

function Row({ id, name, says, on, busy, onPick }: { id: string; name: string; says?: string; on: boolean; busy: boolean; onPick: () => void }) {
  return (
    <button type="button" role="menuitemradio" aria-checked={on} disabled={busy || on} data-model-row={id}
      onClick={onPick}
      className={`flex min-h-[30px] items-baseline gap-2 rounded-[7px] border-l-[3px] px-2 py-1 text-left outline-none focus-visible:ring-1 focus-visible:ring-accent pointer-coarse:min-h-[40px] pointer-coarse:items-center ${
        on ? 'border-accent bg-accent/10' : 'border-transparent hover:bg-panel-2 disabled:opacity-50'}`}>
      <span className="font-semibold text-fg">{name}</span>
      <span className="min-w-0 flex-1 truncate text-[12px] text-fg-muted">{says}</span>
      {on && <span className="text-[11px] font-medium uppercase tracking-[0.06em] text-accent">now</span>}
    </button>
  )
}

/** A model's name and its id, compared as one: "GPT-6.1 Terra", gpt-6.1-terra. */
const slug = (name: string) => name.trim().toLowerCase().replace(/\s+/g, '-')

/** Codex's models, from its own list on this computer. One it refused on this
 *  sign-in is left out; with no list read, the model now stands alone. */
function CodexRows({ model, busy, onPick }: { model: string; busy: boolean; onPick: (id: string) => void }) {
  const listed = useAgentCatalog().entries.find((e) => e.id === 'codex')?.models.filter((m) => !m.refused) ?? []
  const isNow = (m: { id: string; label: string }) => slug(m.id) === slug(model) || slug(m.label) === slug(model)
  const rows = listed.some(isNow) ? listed : [{ id: slug(model), label: model }, ...listed]
  return rows.map((m) => <Row key={m.id} id={m.id} name={m.label} on={isNow(m)} busy={busy} onPick={() => onPick(m.id)} />)
}
