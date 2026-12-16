import { describe, expect, it } from 'vitest'
import type { Settings, Status } from './api'
import { CARDS, SETTINGS, sectionsOf, type SettingsContext } from './settingsRegistry'
import { tileGroups, tileStatus } from './settingsTiles'

const S = { version: '1.2.3' } as Status
const BASE: Settings = { update_checks: true, plan_kind: '', plan_label: '', plan_usd_per_month: 0 }
const set = (p: Partial<Settings>): Settings => ({ ...BASE, ...p })

const OWNER: SettingsContext = { owner: true, app: true, tauri: true, teams: true }
const PAIRED: SettingsContext = { owner: false, app: false, tauri: false, teams: false }

describe('tileStatus', () => {
  it('says nothing it does not know: no settings read, no pill', () => {
    for (const e of SETTINGS) {
      if (e.id === 'settings-about-this-install') continue
      expect(tileStatus(e.id, { s: { version: '' } as Status }), e.id).toBeNull()
    }
  })

  it('names keep awake by its mode', () => {
    expect(tileStatus('settings-keep-awake', { s: S, settings: set({ keep_awake: 'working' }) })).toEqual({ text: 'While working', tone: 'ok' })
    expect(tileStatus('settings-keep-awake', { s: S, settings: set({ keep_awake: 'always' }) })).toEqual({ text: 'Always', tone: 'ok' })
    expect(tileStatus('settings-keep-awake', { s: S, settings: set({ keep_awake: 'off' }) })).toEqual({ text: 'Off' })
    expect(tileStatus('settings-keep-awake', { s: S, settings: set({}) })).toBeNull()
  })

  it('says On or Off for a switch, and nothing when the daemon did not send it', () => {
    expect(tileStatus('settings-memory-between-sessions', { s: S, settings: set({ memory: true }) })).toEqual({ text: 'On', tone: 'ok' })
    expect(tileStatus('settings-memory-between-sessions', { s: S, settings: set({ memory: false }) })).toEqual({ text: 'Off' })
    expect(tileStatus('neighbours', { s: S, settings: set({}) })).toBeNull()
    expect(tileStatus('settings-updates', { s: S, settings: set({ update_checks: false }) })).toEqual({ text: 'Off' })
  })

  it('names the plan, and asks for one not set', () => {
    expect(tileStatus('settings-plan', { s: S, settings: set({ plan_kind: 'flat', plan_label: 'Max' }) })).toEqual({ text: 'Max' })
    expect(tileStatus('settings-plan', { s: S, settings: set({ plan_kind: 'metered' }) })).toEqual({ text: 'API' })
    expect(tileStatus('settings-plan', { s: S, settings: set({}) })).toEqual({ text: 'Not set', tone: 'warn' })
  })

  it('says the mode new sessions start in, Claude Code’s default when none is chosen', () => {
    expect(tileStatus('settings-new-sessions', { s: S, settings: set({ spawn_permission_mode: 'bypassPermissions' }) })?.text).toBe('Bypass permissions')
    expect(tileStatus('settings-new-sessions', { s: S, settings: set({}) })?.text).toBe('Accept edits')
  })

  it('tells a connected Telegram from one failing or not set', () => {
    expect(tileStatus('telegram', { s: S, settings: set({ report_bot_set: true }) })).toEqual({ text: 'Connected', tone: 'ok' })
    expect(tileStatus('telegram', { s: S, settings: set({ report_bot_set: true, alert_last_error: 'Forbidden' }) })).toEqual({ text: 'Failing', tone: 'warn' })
    expect(tileStatus('telegram', { s: S, settings: set({ report_bot_set: false }) })).toEqual({ text: 'Not set' })
  })

  it('reads the plan-limit pause as a share or Off', () => {
    expect(tileStatus('settings-pause-at-the-plan-limit', { s: S, settings: set({ window_stop_pct: 90 }) })).toEqual({ text: 'At 90%', tone: 'ok' })
    expect(tileStatus('settings-pause-at-the-plan-limit', { s: S, settings: set({ window_stop_pct: 0 }) })).toEqual({ text: 'Off' })
  })

  it('reads the version, Teams and the theme from what the page has', () => {
    expect(tileStatus('settings-about-this-install', { s: S })).toEqual({ text: '1.2.3' })
    expect(tileStatus('settings-teams', { s: { ...S, teams: {} } as unknown as Status })).toEqual({ text: 'Joined', tone: 'ok' })
    expect(tileStatus('settings-appearance', { s: S, theme: 'Dark Warm' })).toEqual({ text: 'Dark Warm' })
    expect(tileStatus('settings-appearance', { s: S })).toBeNull()
  })
})

describe('tileGroups', () => {
  it('gives every section a card draws exactly one tile, in its order', () => {
    for (const c of CARDS) {
      const tiles = tileGroups(c.id, OWNER).flatMap((g) => g.entries.map((e) => e.id))
      expect(tiles).toEqual(sectionsOf(c.id, OWNER).map((e) => e.id))
      expect(new Set(tiles).size).toBe(tiles.length)
    }
  })

  it('groups Agents in its three groups, and no other card', () => {
    expect(tileGroups('agents', OWNER).map((g) => g.name)).toEqual(['Start', 'Sign-ins & limits', 'Projects'])
    expect(tileGroups('devices', OWNER).map((g) => g.name)).toEqual([''])
  })

  it('shows a paired device only the tiles of sections it sees', () => {
    expect(tileGroups('agents', PAIRED)).toEqual([])
    expect(tileGroups('devices', PAIRED)).toEqual([])
    expect(tileGroups('apps', PAIRED).flatMap((g) => g.entries.map((e) => e.id))).toEqual(['settings-github'])
    expect(tileGroups('updates', PAIRED).flatMap((g) => g.entries.map((e) => e.id))).toEqual(['settings-storage', 'settings-about-this-install'])
    expect(tileGroups('look', PAIRED).flatMap((g) => g.entries.map((e) => e.id))).toEqual(['settings-appearance'])
  })
})
