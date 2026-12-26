/**
 * Settings → Agents → Status line: what Caprock's line at the bottom of Claude Code
 * shows (internal/statusline). In the app the cockpit already shows cost,
 * turns and limits, so the full line repeats it and takes a terminal row.
 *
 * Full (the default): everything, as before. Short: model, context and the
 * plan windows — the reset time only once the five-hour window is at 80%.
 * Hidden (the one we recommend, never chosen for anyone): the entry stays and
 * prints nothing, so Claude Code draws no row, while the plan windows keep
 * reaching Caprock. Off: Caprock removes its own statusLine entry from Claude
 * Code's settings (never one you set yourself), which also stops the plan
 * windows; any other choice puts it back. The daemon keeps the choice, and
 * the line reads it as it draws. Claude Code without our entry says so here,
 * with a button that puts it in: the mode is Full before anything was ever
 * registered, so picking Full again would change nothing.
 */
import { useState } from 'react'
import { api, errText, type Settings, type StatuslineMode } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { Choice, Section } from './SettingsParts'

const OPTIONS: { value: StatuslineMode; label: string }[] = [
  { value: 'full', label: 'Full' },
  { value: 'short', label: 'Short' },
  { value: 'hidden', label: 'Hidden' },
  { value: 'off', label: 'Off' },
]

export const STATUSLINE_HINT: Record<StatuslineMode, string> = {
  full: 'Model, context, cost, turns, steps and your plan limits, under every Claude Code session.',
  short: 'Model, context and your plan limits; the reset time only once the 5-hour window is at 80%. Cost and counters stay in the cockpit.',
  hidden:
    'No line under Claude Code: the row is gone, and your plan limits still reach Caprock’s cockpit and Cost screen.',
  off: 'Caprock’s line is removed from Claude Code, and that also stops your plan limits reaching Caprock: the cockpit and Cost show them only as last seen. To lose the row but keep the limits, pick Hidden.',
}

/** Shown under every choice but Hidden: the one we suggest, never chosen for anyone. */
export const STATUSLINE_RECOMMEND =
  'Recommended: Hidden. Caprock already shows all of this, and the limits keep coming.'

export function StatuslineSetting() {
  const settings = useApi(() => api.settings(), [], { live: false })
  const [picked, setPicked] = useState<StatuslineMode | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  if (!settings.data) return null
  const value: StatuslineMode = picked ?? settings.data.statusline_mode ?? 'full'
  const inClaude = settings.data.statusline_state
  const save = async (mode: StatuslineMode) => {
    setError('')
    setPicked(mode)
    setBusy(true)
    try {
      await api.saveSettings({ statusline_mode: mode, ...(inClaude === 'none' && mode !== 'off' && { statusline_apply: true }) } as Partial<Settings> as Settings)
      settings.refresh()
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Section id="settings-statusline" title="Status line">
      <Choice label="In Claude Code" value={value} options={OPTIONS} onChange={(m) => void save(m)} />
      {value !== 'off' && inClaude === 'none' && (
        <div className="flex flex-wrap items-center gap-3" data-statusline-missing>
          <p className="text-[12px] leading-relaxed text-warn">Not on in Claude Code yet, so your plan limits do not reach Caprock.</p>
          <button type="button" disabled={busy} onClick={() => void save(value)}
            className="rounded-[6px] border border-border px-3 py-1 text-[13px] text-fg hover:text-accent disabled:opacity-50">Turn on</button>
        </div>
      )}
      {value !== 'off' && inClaude === 'other' && (
        <p className="text-[12px] leading-relaxed text-fg-muted" data-statusline-other>
          Claude Code shows a status line you set yourself. Plan limits reach Caprock only if that line also runs <span className="mono">caprock statusline</span>.
        </p>
      )}
      <p className="text-[12px] leading-relaxed text-fg-muted" data-statusline-hint>
        {STATUSLINE_HINT[value]} A status line you set yourself is never changed.
      </p>
      {value !== 'hidden' && (
        <p className="text-[12px] leading-relaxed text-fg-muted" data-statusline-recommend>
          {STATUSLINE_RECOMMEND}
        </p>
      )}
      {error && <p className="text-[12px] text-danger">{error}</p>}
    </Section>
  )
}
