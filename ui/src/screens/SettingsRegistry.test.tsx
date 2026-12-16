/**
 * The drift test for Settings' six cards (lib/settingsRegistry.ts). Settings
 * draws each section only on its card's page, and every link, the search on
 * the home and the cards themselves go by the registry, so a section drawn
 * with no entry there — or an entry whose controls were renamed — would be a
 * setting nobody can find. This renders every page as the computer Caprock
 * runs on sees it, in the desktop app, joined to a Teams server (every gate
 * open), with the daemon answered at fetch:
 *
 * - every section #/settings/all draws has an entry with a card, and every
 *   entry is drawn there;
 * - every entry's labels are on screen in its section;
 * - every card's page draws exactly its sections, in the registry's order;
 * - every older address (#/settings/phone …) still opens a page, on the card
 *   of the section it names.
 */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { StatusScreen, settingsView } from './Status'
import { CloseSettingsContext } from '@/lib/settingsClose'
import { CARDS, SETTINGS, cardOf } from '@/lib/settingsRegistry'
import { parseHash, SETTINGS_CARDS, type SettingsSection } from '@/lib/router'
import { settingsSectionId } from '@/components/Pairing'

const STATUS = {
  version: '0.0.0-test', pid: 1, started_at: 0, uptime_s: 60, url: 'http://127.0.0.1:1', data_dir: '/tmp/caprock-test',
  executable: '/usr/local/bin/caprock',
  pricing: { version: 'p1', source: 'test', fetched_at: '2026-12-01', user_override: false, models: 1 },
  ui_built: true, claude_available: true, owned_active: 0, loop_k: 5, loop_t_minutes: 10, active_loops: 0,
  orchestration: false, events: 10, retention_days: 0,
  teams: { server: 'https://teams.example.test', team: 'Example', joined_at: 0, reporting: true },
}

/** What the daemon answers, by path: enough for every section to draw its controls. */
function answer(path: string): unknown {
  const p = path.replace(/\?.*$/, '')
  if (p === '/v1/status') return STATUS
  if (p === '/v1/settings') return { update_checks: true, plan_kind: 'flat', plan_label: 'Max', plan_usd_per_month: 100, memory: true, spawn_permission_mode: 'default', end_idle_after: '12h' }
  if (p === '/v1/team') return { team: 'Example', server: 'https://teams.example.test', joined_at: 0, report: true, receive: true, hide_email: false, hide_branch: false, hide_dir: false, exclude: [], running: true, rules: 0 }
  if (p === '/v1/brain/status') return { memories: 0, manual: 0, projects: [], auto: { chosen: true, on: false, enabled: false, claude_found: true, model: '', daily_tokens: 300000, spent: 0, running: false, pending: 0, recent: [] } }
  if (p === '/v1/editors') return { editors: [{ id: 'code', name: 'VS Code' }], preferred: 'code' }
  if (p === '/v1/storage') return { data_dir: '/tmp/caprock-test', total_bytes: 1000, files: [] }
  return undefined
}

/** What the desktop app's shell answers (lib/shell.ts). */
function shellAnswer(cmd: string): unknown {
  if (cmd === 'hotkey_status') return { accelerator: 'CmdOrCtrl+Shift+Space', default: 'CmdOrCtrl+Shift+Space' }
  // Windows and Linux offer the voice model; a Mac draws no section.
  if (cmd === 'voice_model_status') return { offered: true, cpu_ok: true, models: [{ id: 'base', file: 'base.bin', bytes: 1000 }] }
  return null
}

const asked = new Set<string>()
const realFetch = globalThis.fetch
beforeAll(() => {
  globalThis.fetch = vi.fn(async (input: RequestInfo | URL) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.pathname + input.search : input.url
    const body = answer(url)
    asked.add(`${body === undefined ? '404' : '200'} ${url.replace(/\?.*$/, '')}`)
    // Anything not answered above is a daemon without it: each section says so its own way.
    if (body === undefined) return new Response(JSON.stringify({ error: 'not in this test' }), { status: 404, headers: { 'Content-Type': 'application/json' } })
    return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
  }) as typeof fetch
  ;(window as unknown as { __TAURI_INTERNALS__: unknown }).__TAURI_INTERNALS__ = {
    invoke: (cmd: string) => Promise.resolve(shellAnswer(cmd)),
    transformCallback: () => 0,
  }
})
afterAll(() => {
  if (process.env.SETTINGS_DRIFT_PATHS) console.log([...asked].sort().join('\n'))
  globalThis.fetch = realFetch
  delete (window as unknown as { __TAURI_INTERNALS__?: unknown }).__TAURI_INTERNALS__
})
afterEach(() => { cleanup(); location.hash = '' })

/** The ids of the sections drawn, in page order. */
const drawn = () => [...document.querySelectorAll<HTMLElement>('[data-settings-section]')].map((s) => s.id)

/** A section's text and its controls' names (aria-label, placeholder, title). */
function textOf(id: string): string {
  const s = document.getElementById(id)
  if (!s) return ''
  const named = [...s.querySelectorAll('[aria-label],[placeholder],[title]')].map((e) => `${e.getAttribute('aria-label') ?? ''} ${e.getAttribute('placeholder') ?? ''} ${e.getAttribute('title') ?? ''}`)
  return `${s.textContent ?? ''} ${named.join(' ')}`.replace(/\s+/g, ' ')
}

/** Open a page and wait until every one of `want` is drawn; the error names the ones that never were. */
async function open(hash: string, want: string[]): Promise<void> {
  location.hash = hash
  render(<StatusScreen />)
  await waitFor(() => {
    const missing = want.filter((id) => !document.getElementById(id))
    if (missing.length) throw new Error(`not drawn on ${hash}: ${missing.join(', ')}`)
  }, { timeout: 8000 })
}

const ALL = SETTINGS.map((e) => e.id)

describe('Settings registry', () => {
  it('lists every section All settings draws, each on a card, and nothing it does not draw', async () => {
    await open('#/settings/all', ALL)
    const ids = drawn()
    for (const id of ids) expect(cardOf(id), `section ${id} has no card in lib/settingsRegistry.ts`).toBeDefined()
    expect([...ids].sort()).toEqual(SETTINGS.map((e) => e.id).sort())
    // A to Z, as the page's name says.
    const titles = [...document.querySelectorAll<HTMLElement>('[data-settings-section]')].map((s) => s.dataset.settingsSection!)
    expect(titles).toEqual([...titles].sort((a, b) => a.localeCompare(b, 'en', { sensitivity: 'base' })))
  }, 20000)

  it('finds every label of every entry on screen, in its section', async () => {
    await open('#/settings/all', ALL)
    const missing = () => SETTINGS.flatMap((e) => e.labels.filter((l) => !textOf(e.id).includes(l)).map((l) => `${e.id}: "${l}"`))
    // Some sections draw their controls after a read of their own.
    await waitFor(() => { if (missing().length) throw new Error('waiting') }, { timeout: 4000 }).catch(() => {})
    expect(missing()).toEqual([])
  }, 30000)

  for (const card of CARDS) {
    it(`draws ${card.title}'s sections on its page, in its order`, async () => {
      const want = SETTINGS.filter((e) => e.card === card.id).map((e) => e.id)
      await open(`#/settings/${card.id}`, want)
      expect(drawn()).toEqual(want)
      // Each section is exactly one tile, its own header, folded; no title drawn twice.
      const tiles = [...document.querySelectorAll<HTMLElement>('[data-settings-tile]')].map((t) => t.dataset.settingsTile)
      expect(tiles).toEqual(want)
      for (const id of want) {
        const sec = document.getElementById(id)!
        expect(sec.querySelectorAll('[data-settings-tile]'), id).toHaveLength(1)
        expect(sec.querySelector(`[data-settings-tile="${id}"]`), id).toHaveAttribute('aria-expanded', 'false')
      }
      // Every cell of a run of tiles is a section itself (its open state sets the run's columns).
      for (const cell of document.querySelectorAll('[data-settings-tile-grid] > *')) expect(cell.tagName, cell.outerHTML.slice(0, 80)).toBe('SECTION')
      const titles = [...document.querySelectorAll('[data-settings-tiles] h2')].map((h) => h.textContent)
      expect(titles).toEqual(SETTINGS.filter((e) => e.card === card.id).map((e) => e.title))
    }, 20000)
  }

  it('unfolds a section from its tile, and keeps #/settings/all unfolded', async () => {
    await open('#/settings/devices', ['settings-keep-awake'])
    const tile = document.querySelector('[data-settings-tile="settings-keep-awake"]')!
    fireEvent.click(tile)
    await waitFor(() => expect(tile).toHaveAttribute('aria-expanded', 'true'))
    // The body opens inside the tile's own section, under its header.
    const group = screen.getByRole('radiogroup', { name: 'Stay awake' })
    expect(document.getElementById('settings-keep-awake')).toContainElement(group)
    expect(document.getElementById('settings-keep-awake')).toHaveAttribute('data-open')
    fireEvent.click(tile)
    await waitFor(() => expect(tile).toHaveAttribute('aria-expanded', 'false'))
    expect(screen.queryByRole('radiogroup', { name: 'Stay awake' })).toBeNull()
    cleanup()
    await open('#/settings/all', ['settings-keep-awake'])
    expect(document.querySelector('[data-settings-tile]')).toBeNull()
    expect(document.querySelector('#settings-keep-awake header [aria-expanded]')).toHaveAttribute('aria-expanded', 'true')
  }, 20000)

  it('opens every older address on the card of the section it names', () => {
    const old: SettingsSection[] = ['phone', 'telegram', 'computers', 'servers', 'voice', 'brain', 'other-apps']
    for (const s of old) {
      const route = parseHash(`#/settings/${s}`)
      expect(route).toEqual({ name: 'settings', section: s })
      const view = settingsView(route)
      expect(SETTINGS_CARDS).toContain(view)
      expect(view).toBe(cardOf(settingsSectionId(s)))
    }
    expect(settingsView(parseHash('#/settings/phone'))).toBe('devices')
    expect(settingsView(parseHash('#/settings/telegram'))).toBe('apps')
    expect(settingsView(parseHash('#/settings/voice'))).toBe('look')
    expect(settingsView(parseHash('#/settings/brain'))).toBe('second-brain')
    expect(settingsView(parseHash('#/settings/other-apps'))).toBe('agents')
    expect(settingsView(parseHash('#/settings/all'))).toBe('all')
    expect(settingsView(parseHash('#/settings'))).toBe('home')
    expect(settingsView(parseHash('#/settings/nonsense'))).toBe('home')
  })
})

describe('Settings home', () => {
  it('shows the six cards, the shortcuts and All settings A–Z', async () => {
    location.hash = '#/settings'
    render(<StatusScreen />)
    const cards = await screen.findAllByRole('link', { name: /Agents|Devices|Apps & alerts|2nd Brain|Look & input|Updates & privacy/ }, { timeout: 8000 })
    expect([...document.querySelectorAll<HTMLElement>('[data-settings-card]')].map((a) => a.dataset.settingsCard)).toEqual(CARDS.map((c) => c.id))
    expect(cards.length).toBeGreaterThanOrEqual(6)
    expect(screen.getByRole('link', { name: 'All settings A–Z' })).toHaveAttribute('href', '#/settings/all')
    const quick = screen.getByRole('navigation', { name: 'Quick settings' })
    expect([...quick.querySelectorAll('button')].map((b) => b.textContent)).toEqual(['Keep this computer awake', 'New sessions start in', 'When a limit is reached', 'Connect a phone', 'Theme'])
    // The home draws no section itself.
    expect(drawn()).toEqual([])
  }, 20000)

  it('finds a setting on another card by the word people type, and lands on it there', async () => {
    location.hash = '#/settings'
    render(<StatusScreen />)
    const field = await screen.findByRole('searchbox', { name: 'Search settings' }, { timeout: 8000 })
    fireEvent.change(field, { target: { value: 'sleep' } })
    const results = await screen.findByRole('list', { name: 'Settings found' })
    const first = results.querySelector('button')!
    expect(first.textContent).toContain('Devices ›')
    expect(first.textContent).toContain('Keep awake')
    fireEvent.click(first)
    await waitFor(() => expect(location.hash).toBe('#/settings/devices'))
    await waitFor(() => expect(document.getElementById('settings-keep-awake')).toHaveAttribute('data-settings-lit'), { timeout: 4000 })
  }, 20000)

  it('Escape on a card goes back to the home; on the home it closes Settings', async () => {
    const close = vi.fn()
    location.hash = '#/settings/look'
    render(<CloseSettingsContext.Provider value={close}><StatusScreen /></CloseSettingsContext.Provider>)
    await screen.findByRole('heading', { name: 'Look & input', level: 1 }, { timeout: 8000 })
    expect(screen.getByRole('button', { name: 'Back to Settings' })).toBeInTheDocument()
    fireEvent.keyDown(document.body, { key: 'Escape' })
    expect(location.hash).toBe('#/settings')
    expect(close).not.toHaveBeenCalled()
    await act(async () => { window.dispatchEvent(new HashChangeEvent('hashchange')) })
    await screen.findByRole('heading', { name: 'Settings', level: 1 })
    fireEvent.keyDown(document.body, { key: 'Escape' })
    expect(close).toHaveBeenCalledTimes(1)
  }, 20000)
})
