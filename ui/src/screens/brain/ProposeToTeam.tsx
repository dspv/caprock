/**
 * Propose one memory to the team (contract 1.6, issue #1193). Shown only on a
 * computer that joined a Caprock Teams server. The form holds every word that
 * is sent and says where; nothing leaves before *Propose*. The memory itself
 * stays the user's own, whatever the answer.
 */
import { useState } from 'react'
import { api, errText, type TeamDraft, type TeamMemoryKind } from '@/lib/api'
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
  })
  const send = () => run(async () => {
    if (!form) return
    const old = form.current.find((m) => m.id === form.supersedes)
    await api.proposeToTeam({
      memory, kind: form.kind, title: form.title, text: form.text, everywhere: form.everywhere,
      ...(old ? { supersedes: old.id, base: old.revision } : {}),
    })
    setForm(null)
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
      {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
      <div className="flex gap-2">
        <button type="submit" disabled={busy || !form.title.trim()} className="rounded-[6px] bg-accent px-2.5 py-1 text-[12.5px] font-medium text-panel disabled:opacity-50">{busy ? 'Sending…' : 'Propose'}</button>
        <button type="button" className={PLAIN} onClick={() => { setForm(null); setError('') }}>Cancel</button>
      </div>
    </form>
  )
}
