/**
 * The tiles at the top of a Settings card's page (owner, 2026-12-16,
 * translated: "big strokes, pictures, little text" inside each card too).
 *
 * A card's page opens on one big tile per section it draws — the section's
 * icon, its title, and one short status word — with the sections themselves
 * folded below (components/SettingsTiles.tsx). A click on a tile unfolds its
 * section and scrolls to it.
 *
 * The status is said only from what the page already reads — the daemon's
 * status and /v1/settings, the theme kept in this browser — and only when it
 * is known: a value the daemon did not send draws no pill, never a guess.
 */
import type { Settings, Status } from './api'
import { sectionsOf, type SettingsContext, type SettingsEntry } from './settingsRegistry'
import type { SettingsCard } from './router'
import { modeWords } from './permissionMode'

export interface TileStatus {
  text: string
  /** A dot beside the word: on and working, or needing a look. None is neutral. */
  tone?: 'ok' | 'warn'
}

/** What a tile may read: everything here is already on the page. */
export interface TileData {
  s: Status
  /** /v1/settings; undefined until it is read, and on a paired device, which may not read it. */
  settings?: Settings
  /** The theme's name as the picker shows it (this browser's own). */
  theme?: string
}

/** Claude Code's default for a new session when none is chosen (components/SpawnDialog's DEFAULT_MODE). */
const SPAWN_DEFAULT = 'acceptEdits'

function cap(s: string): string {
  return s ? s[0]!.toUpperCase() + s.slice(1) : s
}

function onOff(v: boolean | undefined): TileStatus | null {
  if (v === undefined) return null
  return v ? { text: 'On', tone: 'ok' } : { text: 'Off' }
}

const KEEP_AWAKE: Record<string, string> = { off: 'Off', working: 'While working', always: 'Always' }
const LIMIT: Record<string, string> = { ask: 'Ask me', auto: 'Continue', wait: 'Wait' }
const CLEANUP: Record<string, string> = { off: 'Off', ask: 'Ask', auto: 'Auto' }
const STATUSLINE: Record<string, string> = { full: 'Full', short: 'Short', hidden: 'Hidden', off: 'Off' }

/** One section's status word, or null when the page does not know one. */
export function tileStatus(id: string, d: TileData): TileStatus | null {
  const st = d.settings
  switch (id) {
    case 'settings-new-sessions':
      return st ? { text: cap(modeWords(st.spawn_permission_mode || SPAWN_DEFAULT)) } : null
    case 'settings-statusline':
      return st?.statusline_mode && STATUSLINE[st.statusline_mode] ? { text: STATUSLINE[st.statusline_mode]!, tone: st.statusline_mode === 'off' ? undefined : 'ok' } : null
    case 'settings-plan': {
      if (!st) return null
      if (!st.plan_kind) return { text: 'Not set', tone: 'warn' }
      const label = st.plan_label || (st.plan_kind === 'metered' ? 'API' : '')
      return label ? { text: label } : null
    }
    case 'limit-reached':
      return st?.limit_action && LIMIT[st.limit_action] ? { text: LIMIT[st.limit_action]! } : null
    case 'api-error':
      return onOff(st?.resume_after_api_error)
    case 'settings-pause-at-the-plan-limit':
      if (st?.window_stop_pct === undefined) return null
      return st.window_stop_pct > 0 ? { text: `At ${st.window_stop_pct}%`, tone: 'ok' } : { text: 'Off' }
    case 'settings-worktrees':
      return st?.worktree_cleanup && CLEANUP[st.worktree_cleanup] ? { text: CLEANUP[st.worktree_cleanup]! } : null
    case 'neighbours':
      return onOff(st?.neighbours)
    case 'settings-keep-awake':
      return st?.keep_awake && KEEP_AWAKE[st.keep_awake] ? { text: KEEP_AWAKE[st.keep_awake]!, tone: st.keep_awake === 'off' ? undefined : 'ok' } : null
    case 'settings-desktop-notifications':
      return onOff(st?.notify_approval)
    case 'telegram':
      if (!st || st.report_bot_set === undefined) return null
      if (!st.report_bot_set) return { text: 'Not set' }
      return st.alert_last_error || st.report_last_error ? { text: 'Failing', tone: 'warn' } : { text: 'Connected', tone: 'ok' }
    case 'settings-chat-from-telegram':
      return onOff(st?.telegram_chat)
    case 'settings-teams':
      return d.s.teams ? { text: 'Joined', tone: 'ok' } : null
    case 'settings-memory-between-sessions':
      return onOff(st?.memory)
    case 'settings-appearance':
      return d.theme ? { text: d.theme } : null
    case 'settings-updates':
      return onOff(st?.update_checks)
    case 'settings-about-this-install':
      return d.s.version ? { text: d.s.version } : null
    default:
      return null
  }
}

/** A run of tiles under one heading: Agents has three; every other card one with no heading. */
export interface TileGroup {
  name: string
  entries: SettingsEntry[]
}

/** The tiles a card's page draws here, one per section it draws (`ctx`: a paired device sees fewer), grouped as the card groups them. */
export function tileGroups(card: SettingsCard, ctx: SettingsContext): TileGroup[] {
  const groups: TileGroup[] = []
  for (const e of sectionsOf(card, ctx)) {
    const name = e.group ?? ''
    const last = groups[groups.length - 1]
    if (last && last.name === name) last.entries.push(e)
    else groups.push({ name, entries: [e] })
  }
  return groups
}
