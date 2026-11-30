/**
 * The outcome card of a Talk (ADR-110 P2, .ai/27-talks.md, .ai/04-ui.md §
 * Talks): the decision, the open points, who does what and the sources,
 * proposed by either agent or either person, versioned on both sides, agreed
 * only when both people Accept the same version.
 *
 * - **Accept** sends this side's Accept for the current version only; the
 *   other side's is theirs to press.
 * - **Edit** proposes a new version through the daemon's guard (a card that
 *   names a never-share term is refused); every Accept is of an older one.
 * - **Copy for Slack** copies the card as plain text that survives a paste.
 * - **Keep in 2nd Brain** files it as a decision on this computer only.
 *
 * A card from the other side is shown as data: nothing on it is a button but
 * this side's own.
 */
import { useState } from 'react'
import { errText } from '@/lib/api'
import { copyText } from '@/lib/mdreader'
import { talksApi, type TalkAction, type TalkCard, type TalkOutcome } from '@/lib/talks'
import { CopyIcon } from '@/components/AppIcons'

const BTN = 'inline-flex min-h-10 items-center justify-center gap-1.5 rounded-[10px] px-3.5 text-[14px] font-medium disabled:opacity-60'
const PRIMARY = `${BTN} bg-accent text-bg`
const QUIET = `${BTN} border border-border-strong bg-bg text-fg hover:border-accent`
const AREA = 'w-full rounded-[10px] border border-border-strong bg-bg px-3 py-2 text-[15px] text-fg outline-none placeholder:text-fg-faint focus:border-accent'

/** Who does what as the editor shows it: one line each, `who: what (by when)`. */
export function formatActions(actions: TalkAction[] | undefined): string {
  return (actions ?? []).map((a) => `${a.who ? `${a.who}: ` : ''}${a.what}${a.by ? ` (by ${a.by})` : ''}`).join('\n')
}

/** The editor's who-does-what lines back into actions; a line with no `who:` has no one named. */
export function parseActions(text: string): TalkAction[] {
  return text.split('\n').map((l) => l.trim()).filter(Boolean).map((line) => {
    let rest = line
    let by = ''
    const m = /\s*\(by ([^()]+)\)\s*$/.exec(rest)
    if (m) {
      by = (m[1] ?? '').trim()
      rest = rest.slice(0, m.index).trim()
    }
    let who = ''
    const c = /^([^:]{1,80}):\s+(.+)$/.exec(rest)
    if (c) {
      who = (c[1] ?? '').trim()
      rest = (c[2] ?? '').trim()
    }
    return by ? { who, what: rest, by } : { who, what: rest }
  }).filter((a) => a.what)
}

function lines(text: string): string[] {
  return text.split('\n').map((l) => l.trim()).filter(Boolean)
}

/** Where a version stands, from this side. */
export function cardStatus(c: Pick<TalkCard, 'agreed' | 'accepted_by_me' | 'accepted_by_them'>, partner: string): string {
  const who = partner || 'they'
  if (c.agreed) return `Agreed by you and ${partner || 'them'}`
  if (c.accepted_by_me) return `You accepted · waiting for ${who}`
  if (c.accepted_by_them) return `${partner || 'They'} accepted · waiting for you`
  return 'Not accepted yet by either of you'
}

/** Who proposed a version, as the card names them. */
export function proposedBy(c: Pick<TalkCard, 'side' | 'author'>, partner: string): string {
  const name = partner || 'They'
  if (c.side === 'me') return c.author.kind === 'person' ? 'you' : 'your agent'
  return c.author.kind === 'person' ? name : `${name}'s agent`
}

/** The card's content: decision, open points, who does what, sources. */
export function OutcomeBody({ o }: { o: TalkOutcome }) {
  const head = 'mb-0.5 block text-[11.5px] font-medium text-fg-faint'
  return (
    <div className="grid gap-2 text-[14px] text-fg [overflow-wrap:anywhere]" data-outcome-body>
      <p className="whitespace-pre-wrap font-medium" data-outcome-decision>{o.decision}</p>
      {!!o.open?.length && (
        <div><span className={head}>Open points</span>
          <ul className="list-disc pl-5">{o.open.map((s, i) => <li key={i}>{s}</li>)}</ul>
        </div>
      )}
      {!!o.actions?.length && (
        <div><span className={head}>Who does what</span>
          <ul className="list-disc pl-5" data-outcome-actions>{o.actions.map((a, i) => (
            <li key={i}>{a.who && <span className="font-medium">{a.who}: </span>}{a.what}{a.by && <span className="text-fg-muted"> · by {a.by}</span>}</li>
          ))}</ul>
        </div>
      )}
      {!!o.sources?.length && (
        <div><span className={head}>Sources</span>
          <ul className="list-disc pl-5 text-[13px] text-fg-muted">{o.sources.map((s, i) => <li key={i}>{s}</li>)}</ul>
        </div>
      )}
    </div>
  )
}

/** The editor of a new version: the current one's words to start from, or none. */
function OutcomeEditor({ from, busy, onSubmit, onCancel }: { from?: TalkOutcome; busy: boolean; onSubmit: (o: Omit<TalkOutcome, 'version'>) => void; onCancel: () => void }) {
  const [decision, setDecision] = useState(from?.decision ?? '')
  const [open, setOpen] = useState((from?.open ?? []).join('\n'))
  const [actions, setActions] = useState(formatActions(from?.actions))
  const [sources, setSources] = useState((from?.sources ?? []).join('\n'))
  const label = 'grid gap-1 text-[12px] font-medium text-fg-muted'
  return (
    <form className="grid gap-2" data-outcome-editor onSubmit={(e) => {
      e.preventDefault()
      if (decision.trim()) onSubmit({ decision: decision.trim(), open: lines(open), actions: parseActions(actions), sources: lines(sources) })
    }}>
      <label className={label}>Decision
        <textarea autoFocus rows={2} value={decision} onChange={(e) => setDecision(e.target.value)} className={AREA} data-outcome-edit-decision />
      </label>
      <label className={label}>Open points, one per line
        <textarea rows={2} value={open} onChange={(e) => setOpen(e.target.value)} className={AREA} />
      </label>
      <label className={label}>Who does what, one per line: who: what (by when)
        <textarea rows={2} value={actions} onChange={(e) => setActions(e.target.value)} className={AREA} data-outcome-edit-actions />
      </label>
      <label className={label}>Sources, one per line
        <textarea rows={1} value={sources} onChange={(e) => setSources(e.target.value)} className={AREA} />
      </label>
      <div className="flex flex-wrap gap-2">
        <button type="submit" className={PRIMARY} disabled={busy || !decision.trim()} data-outcome-propose>Propose this version</button>
        <button type="button" className={QUIET} disabled={busy} onClick={onCancel}>Cancel</button>
      </div>
      <p className="text-[12px] text-fg-faint">It goes through your never-share list first. A new version needs both of you to accept it again.</p>
    </form>
  )
}

/**
 * The current version of a Talk's card with this side's buttons, the older
 * versions one tap away; or, with `compose` and no card yet, the editor of
 * a first one.
 */
export function TalkOutcomeCard({ talk, cards, partner, canControl, compose = false, onComposeDone, onChanged }: {
  talk: string
  cards: TalkCard[]
  partner: string
  canControl: boolean
  compose?: boolean
  onComposeDone?: () => void
  onChanged: () => void
}) {
  const [editing, setEditing] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [copied, setCopied] = useState(false)
  const [kept, setKept] = useState('')
  const cur = cards.find((c) => c.current)
  const older = cards.filter((c) => !c.current)
  const act = async (fn: () => Promise<unknown>, after?: () => void) => {
    setBusy(true)
    setError('')
    try { await fn(); after?.(); onChanged() } catch (e) { setError(errText(e)) } finally { setBusy(false) }
  }
  const propose = (o: Omit<TalkOutcome, 'version'>) => void act(() => talksApi.proposeOutcome(talk, o), () => { setEditing(false); onComposeDone?.() })
  if (!cur) {
    if (!compose || !canControl) return null
    return (
      <section aria-label="Outcome card" data-outcome="new" className="my-2 grid gap-2 rounded-[12px] border border-accent/60 bg-panel-2 px-3 py-3">
        <h2 className="text-[14.5px] font-semibold text-fg">New outcome card</h2>
        <OutcomeEditor busy={busy} onSubmit={propose} onCancel={() => onComposeDone?.()} />
        {error && <p role="alert" className="text-[13px] text-danger">{error}</p>}
      </section>
    )
  }
  return (
    <section aria-label="Outcome card" data-outcome={cur.agreed ? 'agreed' : 'proposed'} data-outcome-version={cur.version}
      className={`my-2 grid gap-2 rounded-[12px] border px-3 py-3 ${cur.agreed ? 'border-ok/60 bg-ok/5' : 'border-accent/60 bg-panel-2'}`}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-3">
        <h2 className="text-[14.5px] font-semibold text-fg">Outcome card · version {cur.version}</h2>
        <span className={`text-[12px] ${cur.agreed ? 'font-medium text-ok' : 'text-fg-muted'}`} data-outcome-status>{cardStatus(cur, partner)}</span>
      </div>
      <span className="text-[11.5px] text-fg-faint">Proposed by {proposedBy(cur, partner)}</span>
      {editing ? (
        <OutcomeEditor from={cur.outcome} busy={busy} onSubmit={propose} onCancel={() => setEditing(false)} />
      ) : (
        <>
          <OutcomeBody o={cur.outcome} />
          <div className="flex flex-wrap gap-2">
            {canControl && !cur.accepted_by_me && (
              <button type="button" className={PRIMARY} disabled={busy} onClick={() => void act(() => talksApi.acceptOutcome(talk, cur.hash))} data-outcome-accept>Accept</button>
            )}
            {canControl && <button type="button" className={QUIET} disabled={busy} onClick={() => setEditing(true)} data-outcome-edit>Edit</button>}
            <button type="button" className={QUIET} onClick={() => void copyText(cur.text).then((ok) => { setCopied(ok); if (ok) window.setTimeout(() => setCopied(false), 2000) })} data-outcome-copy>
              <CopyIcon size={14} /> {copied ? 'Copied' : 'Copy for Slack'}
            </button>
            {canControl && (
              <button type="button" className={QUIET} disabled={busy || kept === cur.hash} onClick={() => void act(() => talksApi.keepOutcome(talk, cur.hash), () => setKept(cur.hash))} data-outcome-keep>
                {kept === cur.hash ? 'Kept in 2nd Brain' : 'Keep in 2nd Brain'}
              </button>
            )}
          </div>
          <p className="text-[12px] text-fg-faint">
            {cur.agreed
              ? 'Both of you accepted this version; an edit would need both again.'
              : cur.accepted_by_them
                ? `${partner || 'They'} accepted this version: your Accept makes it agreed.`
                : `Accept is yours alone: it is agreed when ${partner || 'they'} accepts this version too.`} Keep in 2nd Brain stays on this computer.
          </p>
        </>
      )}
      {error && <p role="alert" className="text-[13px] text-danger">{error}</p>}
      {older.length > 0 && (
        <details className="text-[13px] text-fg-muted">
          <summary className="cursor-pointer">Earlier versions ({older.length})</summary>
          <ol className="mt-1 grid gap-1.5">
            {older.slice().reverse().map((c) => (
              <li key={c.hash} className="rounded-[8px] border border-border bg-bg px-2 py-1.5">
                <span className="block text-[11.5px] text-fg-faint">Version {c.version} · by {proposedBy(c, partner)} · {cardStatus(c, partner)}</span>
                <span className="whitespace-pre-wrap">{c.outcome.decision}</span>
              </li>
            ))}
          </ol>
        </details>
      )}
    </section>
  )
}
