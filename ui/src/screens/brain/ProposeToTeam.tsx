/**
 * Propose one memory to the team (contract 1.6, issue #1193). Shown only on a
 * computer that joined a Caprock Teams server. The form holds every word that
 * is sent and says where; nothing leaves before *Propose*. The memory itself
 * stays the user's own, whatever the answer.
 *
 * While the form is open the user's own agent reads it beside the team's
 * memories (issue #1194): one it repeats or updates is offered as the one to
 * replace, and one it contradicts is named with the reason, which goes along
 * for the maintainer. Editing the words does not ask again.
 */
import { useRef, useState } from 'react'
import { api, errText, type TeamDraft, type TeamMemoryKind, type TeamRival } from '@/lib/api'
import { fmtAgo } from '@/lib/format'
import { proposalWord } from '@/lib/teamProposal'
import { useEnrolledSeen } from '@/lib/teamsSeen'
import { useApi } from '@/lib/useApi'

const MAX_TITLE = 120
const MAX_TEXT = 2000
const PLAIN = 'rounded-[6px] border border-border px-2.5 py-1 text-[12px] text-fg-muted hover:text-fg'

export function ProposeToTeam({ memory }: { memory: number }) {
  return useEnrolledSeen() ? <Joined memory={memory} /> : null
}

function Joined({ memory }: { memory: number }) {
  const shared = useApi(() => api.teamShared(), [memory], { live: false })
  const [form, setForm] = useState<(TeamDraft & { everywhere: boolean; supersedes: string }) | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [rivals, setRivals] = useState<TeamRival[] | 'reading' | null>(null)
  const asked = useRef(0)
  if (!shared.data) return null
  const last = shared.data.proposals.find((p) => p.memory === memory)
  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true)
    setError('')
    try { await fn() } catch (e) { setError(errText(e)) } finally { setBusy(false) }
  }
  const open = () => run(async () => {
    const d = await api.teamDraft(memory)
    setForm({ ...d, everywhere: !d.repo, supersedes: d.current.find((m) => m.title === d.title)?.id ?? '' })
    if (d.current.length === 0) return
    const n = ++asked.current
    setRivals('reading')
    void api.teamCompare({ memory, title: d.title, text: d.text, everywhere: !d.repo }).then((r) => {
      if (n !== asked.current) return
      setRivals(r.found)
      const same = r.found.find((f) => f.class !== 'contradicts')
      if (same) setForm((f) => (f && !f.supersedes ? { ...f, supersedes: same.memory } : f))
    }, () => { if (n === asked.current) setRivals(null) })
  })
  const close = () => { asked.current++; setForm(null); setRivals(null); setError('') }
  // Replaced, it is no conflict any more.
  const against = Array.isArray(rivals) ? rivals.filter((r) => r.class === 'contradicts' && r.memory !== form?.supersedes) : []
  const send = () => run(async () => {
    if (!form) return
    const old = form.current.find((m) => m.id === form.supersedes)
    await api.proposeToTeam({
      memory, kind: form.kind, title: form.title, text: form.text, everywhere: form.everywhere,
      ...(old ? { supersedes: old.id, base: old.revision } : {}),
      ...(against.length ? { conflicts: against.map((r) => ({ memory: r.memory, reason: r.reason ?? '' })) } : {}),
    })
    close()
    shared.refresh()
  })
  if (!form) {
    return (
      <div className="grid justify-items-start gap-1.5" data-propose>
        {last && <p className="text-[12px] text-fg-muted [overflow-wrap:anywhere]">Proposed to {shared.data.team} {fmtAgo(last.sent_at)}: {proposalWord(last)}</p>}
        {last?.state !== 'pending' && <button type="button" className={PLAIN} disabled={busy} onClick={() => void open()}>{last ? 'Propose again…' : `Propose to ${shared.data.team}…`}</button>}
        {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
      </div>
    )
  }
  return (
    <form className="grid gap-2 rounded-[7px] border border-border p-2.5 text-[12.5px]" data-propose aria-label={`Propose to ${form.team}`} onSubmit={(e) => { e.preventDefault(); void send() }}>
      <p className="text-fg-muted [overflow-wrap:anywhere]">
        What you see here goes to <b className="text-fg">{form.team}</b> at {form.server}, and nothing else: not the session, not its files. Your team’s maintainers decide; then every teammate’s agents can find it.
      </p>
      <input className="input w-full text-[13px]" value={form.title} maxLength={MAX_TITLE} onChange={(e) => setForm({ ...form, title: e.target.value })} aria-label="Title for the team" />
      <textarea className="input min-h-[96px] w-full resize-y text-[13px] leading-relaxed" value={form.text} maxLength={MAX_TEXT} onChange={(e) => setForm({ ...form, text: e.target.value })} aria-label="Text for the team" />
      <select className="input w-full" value={form.kind} onChange={(e) => setForm({ ...form, kind: e.target.value as TeamMemoryKind })} aria-label="Kind for the team">
        <option value="decision">Decision</option>
        <option value="convention">Convention: how the team does something</option>
        <option value="finding">Finding</option>
      </select>
      {form.repo && (
        <select className="input w-full" value={form.everywhere ? 'all' : 'one'} onChange={(e) => setForm({ ...form, everywhere: e.target.value === 'all' })} aria-label="Where it applies">
          <option value="one">{form.repo.replace(/^https?:\/\//, '')}</option>
          <option value="all">Every repository</option>
        </select>
      )}
      {form.current.length > 0 && (
        <select className="input w-full" value={form.supersedes} onChange={(e) => setForm({ ...form, supersedes: e.target.value })} aria-label="The team memory it replaces">
          <option value="">Replaces nothing</option>
          {form.current.map((m) => <option key={m.id} value={m.id}>Replaces: {m.title}</option>)}
        </select>
      )}
      {rivals === 'reading' && <p role="status" className="text-fg-muted">Your agent is reading it beside the team’s memories. You can propose without waiting.</p>}
      {against.map((r) => (
        <div key={r.memory} data-rival className="grid gap-1 rounded-[6px] border border-warning/40 p-2 [overflow-wrap:anywhere]">
          <p className="text-fg"><b>Contradicts “{r.title}”:</b> {r.reason}</p>
          {r.text && <p className="whitespace-pre-wrap text-fg-muted">{r.text}</p>}
          <p className="text-fg-muted">This goes along, so a maintainer sees both. If yours takes its place, say so:{' '}
            <button type="button" className="text-accent underline-offset-2 hover:underline" onClick={() => setForm({ ...form, supersedes: r.memory })}>Replace it</button>
          </p>
        </div>
      ))}
      {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
      <div className="flex gap-2">
        <button type="submit" disabled={busy || !form.title.trim()} className="rounded-[6px] bg-accent px-2.5 py-1 text-[12.5px] font-medium text-panel disabled:opacity-50">{busy ? 'Sending…' : 'Propose'}</button>
        <button type="button" className={PLAIN} onClick={close}>Cancel</button>
      </div>
    </form>
  )
}
