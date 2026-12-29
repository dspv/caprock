/**
 * Settings → Agents → Sessions in one repository (ADR-123): whether live sessions in
 * one checkout are told about each other at their hooks and may leave each
 * other short messages through Caprock's MCP tools — across subscriptions,
 * which Claude Code's own peer messaging does not reach. On by default.
 * Placed with the other things Caprock does to a running agent.
 */
import { useState } from 'react'
import { api, errText, isPairedDevice, type HandoverRule, type Settings } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { Section } from './SettingsParts'
import { dateWords } from '../lib/dateformat'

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
        Claude Code sessions on different subscriptions cannot see each other, even in one folder. Caprock tells each live session which others work in the same repository, on what, and which files they edited lately; warns one about to write a file another just changed; and lets them leave each other short messages with its MCP tools. They can also message a session in another repository, or on another of your own computers once you linked them with each other, through your end-to-end encrypted link. Messages are deleted after a day.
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

/** "Checkout page (shop) → Migrations (shop)", or "anything in shop → anything in api". */
function ruleText(r: HandoverRule): string {
  const side = (name: string | undefined, repo: string) => (name ? `${name} (${repo})` : `anything in ${repo}`)
  return `${side(r.from_name, r.from_repository)} → ${side(r.to_name, r.to_repository)}`
}

function day(ms: number): string {
  return dateWords(new Date(ms), [], { year: 'numeric', month: 'short', day: 'numeric' })
}

/**
 * Hand-overs (ADR-127): a message from another session is never the user's
 * instruction; a task passed on the user's behalf is approved by the user,
 * on this computer or a paired phone. Listed here, on the computer only:
 *
 * - the standing rules (amended 2026-12-08), each with what it covers, when
 *   and where it was set, how often it delivered, and Remove — made only by
 *   an Approve on the card, never here or by an agent;
 * - the phones whose key approves, each with Forget: a phone whose storage
 *   was cleared enrols a new key at its next Approve, and forgetting grants
 *   nothing.
 */
function HandoverApprovers() {
  const v = useApi(() => (isPairedDevice() ? Promise.resolve(undefined) : api.handovers('pending')), [], { live: false })
  const [error, setError] = useState('')
  const approvers = Array.isArray(v.data?.approvers) ? v.data.approvers : []
  const rules = Array.isArray(v.data?.rules) ? v.data.rules : []
  const act = async (f: () => Promise<unknown>) => {
    setError('')
    try {
      await f()
      v.refresh?.()
    } catch (e) {
      setError(errText(e))
    }
  }
  return (
    <div className="grid gap-1.5" data-handover-approvers>
      <p className="text-[12px] leading-relaxed text-fg-muted">
        What one session tells another is a colleague’s note, never your instruction. To pass a task on your behalf, a session asks you (hand_over), and you approve it here or on your paired phone; only then is it typed into the other session as yours.
        {v.data && (approvers.length
          ? ` Phones that approve: ${approvers.map((a) => a.name).join(', ')}.`
          : '')}
      </p>
      {approvers.map((a) => (
        <div key={a.device_id} className="flex items-center gap-2 text-[12.5px] text-fg">
          <span className="min-w-0 flex-1 truncate">{a.name}</span>
          <button type="button" onClick={() => void act(() => api.forgetHandoverApprover(a.device_id))} className="rounded-[6px] px-2 py-0.5 text-[12px] text-fg-muted hover:text-fg">
            Forget its key
          </button>
        </div>
      ))}
      {v.data && (
        <div className="grid gap-1" data-handover-rules>
          <p className="text-[12.5px] font-medium text-fg">Always allowed</p>
          {rules.length === 0 ? (
            <p className="text-[12px] text-fg-muted">
              None. <em>Always allow</em> on a hand-over’s card delivers that kind at once from then on, with a line in the receiving session saying which rule approved it.
            </p>
          ) : rules.map((r) => (
            <div key={r.id} className="flex items-center gap-2 text-[12.5px] text-fg" data-handover-rule={r.id}>
              <span className="min-w-0 flex-1">
                <span className="[overflow-wrap:anywhere]">{ruleText(r)}</span>
                <span className="block text-[11.5px] text-fg-faint">
                  Rule {r.id}, set {day(r.created_at)} on {r.created_via === 'phone' ? 'your phone' : 'this computer'}
                  {r.uses > 0 ? ` · used ${r.uses} ${r.uses === 1 ? 'time' : 'times'}, last ${day(r.last_used_at ?? r.created_at)}` : ' · not used yet'}
                </span>
              </span>
              <button type="button" onClick={() => void act(() => api.removeHandoverRule(r.id))} className="rounded-[6px] px-2 py-0.5 text-[12px] text-fg-muted hover:text-fg">
                Remove
              </button>
            </div>
          ))}
        </div>
      )}
      {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
    </div>
  )
}
