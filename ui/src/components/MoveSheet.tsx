/**
 * *Continue on another computer* (ADR-137): the menus' item, the sheet that
 * says what goes and what stays before anything is sent, then moves it, and
 * the line an ended session keeps about where it went on.
 */
import { useEffect, useRef, useState } from 'react'
import { errText, type SessionSummary } from '@/lib/api'
import { machineSessionRoute, useMachines } from '@/lib/machines'
import {
  checkMove, closeMove, goesAlong, movable, moveLabel, moveMachines, moveNotes, moveWarnings, openMove, runMove, staysBehind, stepText, useMoveTarget,
  type MoveCheck, type MoveProgress, type MoveResult, type MoveTarget,
} from '@/lib/moveSession'
import { ForwardIcon } from './AppIcons'
import { MenuItem } from './RowMenu'
import { Sheet, SheetButton } from './Sheet'

/** A row menu's item; nothing for a session that cannot move, or with no computer to move it to. */
export function MoveMenuItem({ session, from = '', title, onPick }: {
  session: Pick<SessionSummary, 'session_id' | 'agent' | 'kind' | 'cwd'>
  /** The computer it is on; '' for this one. */
  from?: string
  title: string
  onPick: () => void
}) {
  const machines = moveMachines(useMachines().data)
  const label = movable(session) ? moveLabel(machines, from) : ''
  if (!label) return null
  return <MenuItem icon={<ForwardIcon size={14} />} label={label} onClick={() => { onPick(); openMove({ session: session.session_id, from, title }) }} />
}

/** "Continues on M5 · Open": an ended session that was moved. */
export function MovedTo({ s }: { s: Pick<SessionSummary, 'moved_to' | 'status'> | undefined }) {
  const to = s?.status === 'ended' ? s.moved_to : undefined
  if (!to) return null
  return (
    <p data-moved-to className="text-[13px] leading-snug text-fg">
      This conversation continues on {to.name || 'another computer'}.
      {to.machine && <> <a className="text-accent hover:underline" href={machineSessionRoute(to.machine, to.session_id)}>Open it there</a></>}
    </p>
  )
}

/** The sheet, mounted once per page. `onMoved` opens the session where it is now. */
export function MoveHost({ onMoved }: { onMoved: (r: MoveResult, title: string) => void }) {
  const target = useMoveTarget()
  if (!target) return null
  return <MoveSheet key={`${target.from}/${target.session}`} target={target} onMoved={onMoved} />
}

/** How long before a session in a turn is looked at again. */
const RECHECK_MS = 4000

function MoveSheet({ target, onMoved }: { target: MoveTarget; onMoved: (r: MoveResult, title: string) => void }) {
  const list = useMachines()
  const places = [
    ...(target.from ? [{ id: '', name: 'This computer' }] : []),
    ...moveMachines(list.data).filter((m) => m.id !== target.from),
  ]
  const [picked, setPicked] = useState<string>()
  const to = picked ?? places[0]?.id
  const [check, setCheck] = useState<{ to: string; c: MoveCheck }>()
  const [error, setError] = useState('')
  const [round, setRound] = useState(0)
  const [progress, setProgress] = useState<MoveProgress>()
  const [done, setDone] = useState<{ r: MoveResult; notes: string[] }>()
  // Closed while it starts there, which nothing can call back: it goes on,
  // and the sheet returns only with something to say.
  const [hidden, setHidden] = useState(false)
  useEffect(() => { setHidden(false) }, [target])
  const abort = useRef<AbortController | null>(null)
  const moving = progress !== undefined

  const { session, from } = target
  useEffect(() => {
    if (to === undefined || moving || done) return
    const ac = new AbortController()
    let again: number | undefined
    checkMove({ session, from }, to, ac.signal).then(
      (c) => {
        setCheck({ to, c })
        if (c.state === 'wait') again = window.setTimeout(() => setRound((r) => r + 1), RECHECK_MS)
      },
      (e: unknown) => { if (!ac.signal.aborted) setError(errText(e)) },
    )
    return () => { ac.abort(); window.clearTimeout(again) }
  }, [session, from, to, round, moving, done])
  useEffect(() => () => abort.current?.abort(), [])

  const c = check?.to === to ? check?.c : undefined
  const missing = c?.state === 'missing'
  const ready = !!c && !c.refusal && !moving && !done
  const retry = () => { setError(''); setCheck(undefined); setRound((r) => r + 1) }

  const go = async () => {
    if (!c || to === undefined) return
    setError('')
    setProgress({ step: 'reading' })
    abort.current = new AbortController()
    try {
      const r = await runMove(target, to, missing, setProgress, abort.current.signal)
      onMoved(r, target.title)
      const notes = moveNotes(r, c.from)
      if (notes.length === 0) { closeMove(); return }
      setDone({ r, notes })
    } catch (e) {
      if (!abort.current?.signal.aborted) { setError(errText(e)); setCheck(undefined); setRound((x) => x + 1) }
    }
    abort.current = null
    setProgress(undefined)
    setHidden(false)
  }
  const held = progress?.step === 'starting'
  const close = () => { if (held) setHidden(true); else closeMove() }
  if (hidden) return null

  return (
    <Sheet
      title={done ? `Now on ${done.r.name}` : target.from ? 'Continue on this computer' : 'Continue on another computer'}
      label="Continue on another computer"
      onClose={close}
      footer={done
        ? <SheetButton primary onClick={closeMove}>Done</SheetButton>
        : <>
            <SheetButton onClick={close}>{held ? 'Close' : 'Cancel'}</SheetButton>
            {(c?.refusal || error) && !moving && !ready
              ? <SheetButton onClick={retry}>Check again</SheetButton>
              : <SheetButton primary data-move-session disabled={!ready} onClick={() => void go()}>{moving ? 'Moving…' : missing ? 'Clone and move' : 'Move'}</SheetButton>}
          </>}
    >
      <div className="grid gap-3.5 px-5 py-4 text-[13.5px] leading-[1.5] text-fg-muted">
        {target.title && <p className="truncate font-medium text-fg" title={target.title}>{target.title}</p>}
        {done ? <Lines items={done.notes} /> : (
          <>
            {places.length === 0 && !list.loading && <p>No other computer is linked with control. Link one in Settings → Computers.</p>}
            {places.length > 1 && (
              <fieldset disabled={moving} className="grid gap-1">
                <legend className="mb-1 text-[13px] font-medium">Where to</legend>
                {places.map((p) => (
                  <label key={p.id || 'here'} className="flex items-center gap-2 text-fg">
                    <input type="radio" name="move-to" checked={p.id === to} onChange={() => { setError(''); setPicked(p.id) }} />
                    {p.name}
                  </label>
                ))}
              </fieldset>
            )}
            {to !== undefined && !c && !error && !moving && <p role="status">Looking at both computers…</p>}
            {c && !c.refusal && (
              <>
                <section aria-label="Goes along">
                  <h3 className="mb-1 text-[13px] font-medium text-fg">Goes to {c.to}</h3>
                  <Lines items={goesAlong(c)} />
                </section>
                <section aria-label="Stays">
                  <h3 className="mb-1 text-[13px] font-medium text-fg">Stays on {c.from}</h3>
                  <Lines items={staysBehind(c)} />
                </section>
                {moveWarnings(c).map((w) => <p key={w} data-move-warning className="text-warn">{w}</p>)}
                {missing && <p>This repository is not on {c.to} yet. It is cloned there first, from <span className="mono break-all text-fg">{c.clone_url}</span>.</p>}
              </>
            )}
            {c?.refusal && <p role="alert" className={c.state === 'wait' ? 'text-fg' : 'text-danger'}>{c.refusal}.{c.state === 'wait' && ' This is checked again by itself.'}</p>}
            {progress && (
              <div className="grid gap-1.5" role="status">
                <p className="text-fg">{stepText(progress, c?.to ?? '')}</p>
                {progress.step === 'sending' && !!progress.total && (
                  <div aria-hidden className="h-[4px] overflow-hidden rounded-full bg-panel-2">
                    <div className="h-full rounded-full bg-accent" style={{ width: `${((progress.sent ?? 0) / progress.total) * 100}%` }} />
                  </div>
                )}
              </div>
            )}
            {error && <p role="alert" className="break-words text-danger">{error}</p>}
          </>
        )}
      </div>
    </Sheet>
  )
}

function Lines({ items }: { items: readonly string[] }) {
  return <ul className="grid list-disc gap-0.5 pl-4">{items.map((t) => <li key={t} className="break-words">{t}</li>)}</ul>
}
