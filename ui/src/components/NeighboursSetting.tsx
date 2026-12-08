/**
 * Settings → Sessions in one repository (ADR-123): whether live sessions in
 * one checkout are told about each other at their hooks and may leave each
 * other short messages through Caprock's MCP tools — across subscriptions,
 * which Claude Code's own peer messaging does not reach. On by default.
 * Placed with the other things Caprock does to a running agent.
 */
import { useState } from 'react'
import { api, errText, isPairedDevice, type Settings } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { Section } from './SettingsParts'

export function NeighboursSetting() {
  const st = useApi(() => api.settings(), [], { live: false })
  const [draft, setDraft] = useState<boolean | undefined>(undefined)
  const [error, setError] = useState('')
  const on = draft ?? st.data?.neighbours ?? true
  const save = async (v: boolean) => {
    setDraft(v)
    setError('')
    try {
      await api.saveSettings({ neighbours: v } as Settings)
      st.refresh?.()
    } catch (e) {
      setError(errText(e))
      setDraft(undefined)
    }
  }
  return (
    <Section id="neighbours" title="Sessions in one repository">
      <p className="text-[12px] leading-relaxed text-fg-muted">
        Claude Code sessions on different subscriptions cannot see each other, even in one folder. Caprock tells each live session which others work in the same repository, on what, and which files they edited lately; warns one about to write a file another just changed; and lets them leave each other short messages with its MCP tools. Messages stay on this computer and are deleted after a day.
      </p>
      {st.data && (
        <label className="flex cursor-pointer items-center gap-2 text-[13px] text-fg">
          <input type="checkbox" checked={on} onChange={(e) => void save(e.target.checked)} className="accent-[var(--color-accent)]" />
          Let sessions in the same repository see and message each other
        </label>
      )}
      {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
      <HandoverApprovers />
    </Section>
  )
}

/**
 * Hand-overs (ADR-127): a message from another session is never the user's
 * instruction; a task passed on the user's behalf is approved on a paired
 * phone. The phones whose key approves are listed, each with Forget — the
 * computer's own: a phone whose storage was cleared enrols a new key at its
 * next Approve, and forgetting grants nothing.
 */
function HandoverApprovers() {
  const v = useApi(() => (isPairedDevice() ? Promise.resolve(undefined) : api.handovers('pending')), [], { live: false })
  const [error, setError] = useState('')
  const approvers = Array.isArray(v.data?.approvers) ? v.data.approvers : []
  const forget = async (id: string) => {
    setError('')
    try {
      await api.forgetHandoverApprover(id)
      v.refresh?.()
    } catch (e) {
      setError(errText(e))
    }
  }
  return (
    <div className="grid gap-1.5" data-handover-approvers>
      <p className="text-[12px] leading-relaxed text-fg-muted">
        What one session tells another is a colleague’s note, never your instruction. To pass a task on your behalf, a session asks you (hand_over), and you approve it on your paired phone; only then is it typed into the other session as yours.
        {v.data && (approvers.length
          ? ` Approves: ${approvers.map((a) => a.name).join(', ')}.`
          : ' No phone approves yet: a paired phone that may control Caprock does from its first Approve.')}
      </p>
      {approvers.map((a) => (
        <div key={a.device_id} className="flex items-center gap-2 text-[12.5px] text-fg">
          <span className="min-w-0 flex-1 truncate">{a.name}</span>
          <button type="button" onClick={() => void forget(a.device_id)} className="rounded-[6px] px-2 py-0.5 text-[12px] text-fg-muted hover:text-fg">
            Forget its key
          </button>
        </div>
      ))}
      {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
    </div>
  )
}
