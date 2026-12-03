/**
 * Settings → Sessions in one repository (ADR-123): whether live sessions in
 * one checkout are told about each other at their hooks and may leave each
 * other short messages through Caprock's MCP tools — across subscriptions,
 * which Claude Code's own peer messaging does not reach. On by default.
 * Placed with the other things Caprock does to a running agent.
 */
import { useState } from 'react'
import { api, errText, type Settings } from '@/lib/api'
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
    </Section>
  )
}
