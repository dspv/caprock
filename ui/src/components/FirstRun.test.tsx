import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { FirstRunWelcome, resetWelcomeHandover } from './FirstRun'
import { hydratePrompts, promptAt, resetPrompts, resetPromptsHydrated } from '@/lib/prompts'
import { resetNudgeSlots } from '@/lib/nudges'
import { resetAppUpdate } from '@/lib/appupdate'
import { codeApi } from '@/lib/machines'

const h = vi.hoisted(() => ({ saved: [] as unknown[] }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      settings: async () => ({ update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0 }),
      saveSettings: async (s: unknown) => { h.saved.push(s); return s },
    },
  }
})

const waiting = { state: 'waiting' as const, code: 'K7Q-4MZ-81X', expires_at: Date.now() + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online' }

describe('the first open’s welcome (ADR-108, 2026-12-15)', () => {
  beforeEach(() => {
    resetPrompts()
    resetPromptsHydrated()
    resetNudgeSlots()
  })
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
    resetPrompts()
    resetPromptsHydrated()
    resetNudgeSlots()
  })

  it('asks a new install whether this is its first Caprock; the first answer closes it for good', async () => {
    act(() => hydratePrompts({}))
    render(<FirstRunWelcome />)
    const dialog = await screen.findByRole('dialog', { name: 'Welcome to Caprock' })
    expect(dialog.textContent).toContain('Is this your first Caprock?')
    fireEvent.click(screen.getByRole('button', { name: /This is my first Caprock/ }))
    await vi.waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(promptAt('welcome-done')).toBeGreaterThan(0)
  })

  it('I use Caprock on another computer shows this computer’s code', async () => {
    vi.spyOn(codeApi, 'state').mockResolvedValue({ state: 'none' })
    const show = vi.spyOn(codeApi, 'show').mockResolvedValue(waiting)
    act(() => hydratePrompts({}))
    render(<FirstRunWelcome />)
    fireEvent.click(await screen.findByRole('button', { name: /I use Caprock on another computer/ }))
    await vi.waitFor(() => expect(document.querySelector('[data-join-code="K7Q-4MZ-81X"]')).toBeTruthy())
    expect(show).toHaveBeenCalledTimes(1)
    expect(document.querySelector('[data-first-run]')!.getAttribute('data-first-run')).toBe('link')
    // The same Connect screen as in Settings, its code shown to join.
    expect(show).toHaveBeenCalledWith(true, expect.anything())
    expect(screen.getByText('Type this code on your other computer')).toBeTruthy()
    expect(screen.queryByLabelText('Type the other computer\'s code')).toBeNull()
    // Back to the question, the code still shown on the daemon.
    fireEvent.click(screen.getByRole('button', { name: 'Back' }))
    expect(screen.getByRole('button', { name: /This is my first Caprock/ })).toBeTruthy()
  })

  it('never greets an install that answered anything before', () => {
    act(() => hydratePrompts({ 'star-done': 1 }))
    render(<FirstRunWelcome />)
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('is not asked again once answered', () => {
    act(() => hydratePrompts({}))
    act(() => hydratePrompts({ 'welcome-done': Date.now() }))
    render(<FirstRunWelcome />)
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})

describe('in the app: one welcome screen (owner, 2026-12-16)', () => {
  let handed: { updates: boolean; link: boolean } | null
  let asked: boolean
  let invoke: ReturnType<typeof vi.fn>

  // Fresh modules per test (rule 13): the plan cache (usePlan), the updater
  // store, the prompts and the nudge slot are module state.
  async function load() {
    vi.resetModules()
    const prompts = await import('@/lib/prompts')
    const first = await import('./FirstRun')
    const ask = await import('./AppUpdateAsk')
    const machines = await import('@/lib/machines')
    return { prompts, FirstRunWelcome: first.FirstRunWelcome, AppUpdateAsk: ask.AppUpdateAsk, codeApi: machines.codeApi }
  }

  beforeEach(() => {
    h.saved = []
    asked = false
    handed = null
    invoke = vi.fn(async (cmd: string) => {
      if (cmd === 'app_welcome') { const w = handed; handed = null; return w }
      if (cmd === 'app_update_status') return { version: '0.235.0', supported: true, asked, phase: 'idle' }
      if (cmd === 'app_update_asked') { asked = true; return undefined }
      throw new Error(cmd)
    })
    ;(window as unknown as { __TAURI_INTERNALS__: unknown }).__TAURI_INTERNALS__ = { invoke }
    localStorage.clear()
  })
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
    delete (window as unknown as { __TAURI_INTERNALS__?: unknown }).__TAURI_INTERNALS__
    resetWelcomeHandover()
    resetAppUpdate()
    localStorage.clear()
  })

  it('applies what the app’s own first page answered, and asks nothing more', async () => {
    // The shell marked the update question answered when Start was pressed.
    handed = { updates: true, link: false }
    asked = true
    const m = await load()
    act(() => m.prompts.hydratePrompts({}))
    render(<><m.FirstRunWelcome /><m.AppUpdateAsk /></>)
    await vi.waitFor(() => expect(m.prompts.promptAt('welcome-done')).toBeGreaterThan(0))
    expect(h.saved).toContainEqual({ update_checks: true })
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('the update switch left off turns nothing on', async () => {
    handed = { updates: false, link: false }
    asked = true
    const m = await load()
    act(() => m.prompts.hydratePrompts({}))
    render(<m.FirstRunWelcome />)
    await vi.waitFor(() => expect(m.prompts.promptAt('welcome-done')).toBeGreaterThan(0))
    expect(h.saved).toEqual([])
  })

  it('“another computer” on the app’s page opens straight on this computer’s code', async () => {
    handed = { updates: true, link: true }
    asked = true
    const m = await load()
    vi.spyOn(m.codeApi, 'state').mockResolvedValue({ state: 'none' })
    vi.spyOn(m.codeApi, 'show').mockResolvedValue(waiting)
    act(() => m.prompts.hydratePrompts({}))
    render(<m.FirstRunWelcome />)
    await vi.waitFor(() => expect(document.querySelector('[data-join-code="K7Q-4MZ-81X"]')).toBeTruthy())
    expect(document.querySelector('[data-first-run]')!.getAttribute('data-first-run')).toBe('link')
    expect(m.prompts.promptAt('welcome-done')).toBeUndefined()
  })

  it('without the app’s page, the sheet carries the update switch and the separate card stays away', async () => {
    const m = await load()
    act(() => m.prompts.hydratePrompts({}))
    render(<><m.FirstRunWelcome /><m.AppUpdateAsk /></>)
    const dialog = await screen.findByRole('dialog', { name: 'Welcome to Caprock' })
    const sw = await screen.findByRole('switch', { name: 'Check for updates' })
    expect(sw).toHaveAttribute('aria-checked', 'true')
    expect(dialog).toHaveTextContent('Nothing about you or your work is sent')
    expect(screen.queryByRole('dialog', { name: 'Check for updates automatically?' })).toBeNull()
    fireEvent.click(sw)
    fireEvent.click(screen.getByRole('button', { name: /This is my first Caprock/ }))
    await vi.waitFor(() => expect(invoke).toHaveBeenCalledWith('app_update_asked', {}))
    expect(h.saved).toEqual([])
    await vi.waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })
})
